package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/forgebox/forgebox/internal/cgroups"
	"github.com/forgebox/forgebox/internal/model"
	"github.com/forgebox/forgebox/internal/namespace"
	"github.com/forgebox/forgebox/internal/security"
	"github.com/forgebox/forgebox/internal/store"
)

type Runtime struct {
	Store   *store.Store
	Cgroups *cgroups.Manager
	mu      sync.Mutex
}

func New(s *store.Store) *Runtime {
	root := os.Getenv("FORGEBOX_CGROUP_ROOT")
	if root == "" {
		root = "/sys/fs/cgroup/forgebox"
	}
	return &Runtime{Store: s, Cgroups: cgroups.New(root)}
}

func (r *Runtime) Create(name, root string, cmd []string, limits model.Limits, extraDeny ...string) (model.Container, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" {
		return model.Container{}, errors.New("container name is required")
	}
	if len(name) > 63 {
		return model.Container{}, errors.New("container name must be 63 characters or fewer")
	}
	for i, ch := range name {
		valid := ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || (i > 0 && (ch == '-' || ch == '_' || ch == '.'))
		if !valid {
			return model.Container{}, errors.New("container name must start with a letter or digit and contain only letters, digits, dot, underscore, or hyphen")
		}
	}
	if root == "" {
		return model.Container{}, errors.New("rootfs directory is required")
	}
	if len(cmd) == 0 {
		return model.Container{}, errors.New("command is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return model.Container{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return model.Container{}, fmt.Errorf("resolve rootfs: %w", err)
	}
	fi, err := os.Stat(root)
	if err != nil {
		return model.Container{}, fmt.Errorf("rootfs: %w", err)
	}
	if !fi.IsDir() {
		return model.Container{}, errors.New("rootfs must be a directory")
	}
	if err = validateLimits(limits); err != nil {
		return model.Container{}, err
	}
	if err = security.Validate(extraDeny); err != nil {
		return model.Container{}, err
	}
	if _, err = r.Store.Get(name); err == nil {
		return model.Container{}, fmt.Errorf("container name %q already exists", name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return model.Container{}, err
	}
	return r.Store.Create(model.Container{Name: name, RootFS: root, Command: cmd, State: model.Created, Limits: limits, Hostname: name, SeccompDeny: extraDeny})
}

func (r *Runtime) Start(id string, foreground bool) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, err := r.Store.Get(id)
	if err != nil {
		return 0, err
	}
	c = r.reconcileLocked(c)
	if c.State == model.Running && alive(c.PID) {
		return c.PID, errors.New("container is already running")
	}
	if err = r.Cgroups.Create(c.ID, c.Limits); err != nil {
		return 0, err
	}
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	logFile, err := r.openLog(c.ID)
	if err != nil {
		_ = r.Cgroups.Remove(c.ID)
		return 0, err
	}
	logClosed := false
	closeLog := func() {
		if !logClosed {
			_ = logFile.Close()
			logClosed = true
		}
	}
	defer closeLog()
	childGate, parentGate, err := os.Pipe()
	if err != nil {
		_ = r.Cgroups.Remove(c.ID)
		return 0, err
	}
	parentReady, childReady, err := os.Pipe()
	if err != nil {
		childGate.Close()
		parentGate.Close()
		_ = r.Cgroups.Remove(c.ID)
		return 0, err
	}
	args := append([]string{"--internal-init"}, c.Command...)
	proc := exec.Command(exe, args...)
	proc.Stdin = os.Stdin
	if foreground {
		proc.Stdout = io.MultiWriter(os.Stdout, logFile)
		proc.Stderr = io.MultiWriter(os.Stderr, logFile)
	} else {
		proc.Stdout = logFile
		proc.Stderr = logFile
	}
	proc.ExtraFiles = []*os.File{childGate, childReady}
	hostUID, hostGID := namespaceHostIDs(exe)
	nsAttr, err := namespace.RootSysProcAttr(hostUID, hostGID)
	if err != nil {
		childGate.Close()
		parentGate.Close()
		childReady.Close()
		parentReady.Close()
		_ = r.Cgroups.Remove(c.ID)
		return 0, fmt.Errorf("prepare user namespace mappings: %w", err)
	}
	nsAttr.Cloneflags = syscall.CLONE_NEWUSER | syscall.CLONE_NEWPID | syscall.CLONE_NEWUTS | syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC
	proc.SysProcAttr = &nsAttr
	if err = proc.Start(); err != nil {
		childGate.Close()
		parentGate.Close()
		childReady.Close()
		parentReady.Close()
		_ = r.Cgroups.Remove(c.ID)
		return 0, fmt.Errorf("start namespace init (UID/GID map host uid=%d gid=%d; Go's synchronized mapping or child exec failed; check namespace permissions and mapped-user access to the ForgeBox binary path): %w", hostUID, hostGID, err)
	}
	_ = childGate.Close()
	_ = childReady.Close()
	c.PID = proc.Process.Pid
	c.State = model.Running
	c.ExitCode = nil
	cleanup := func() {
		_ = proc.Process.Kill()
		_ = parentGate.Close()
		_ = parentReady.Close()
		_ = proc.Wait()
		_ = r.Cgroups.Remove(c.ID)
	}
	if err = r.Cgroups.Attach(c.ID, c.PID); err != nil {
		cleanup()
		return 0, err
	}
	config, e := json.Marshal(c)
	if e != nil {
		cleanup()
		return 0, e
	}
	if _, e = io.Copy(parentGate, bytes.NewReader(config)); e != nil {
		cleanup()
		return 0, fmt.Errorf("send container config to init: %w", e)
	}
	_ = parentGate.Close()
	readyResult := make(chan error, 1)
	go func() {
		var ready [1]byte
		_, e := io.ReadFull(parentReady, ready[:])
		if e == nil && ready[0] != 1 {
			e = errors.New("namespace init returned an invalid readiness signal")
		}
		readyResult <- e
	}()
	select {
	case err = <-readyResult:
		_ = parentReady.Close()
		if err != nil {
			cleanup()
			return 0, fmt.Errorf("container init exited before workload became ready (inspect container logs): %w", err)
		}
	case <-time.After(10 * time.Second):
		cleanup()
		return 0, errors.New("timed out waiting for container namespace and workload initialization")
	}
	if err = r.Store.Save(c); err != nil {
		cleanup()
		return 0, err
	}
	if !foreground {
		closeLog()
		go r.waitDetached(c, proc)
		return c.PID, nil
	}
	err = proc.Wait()
	c.PID = 0
	c.State = model.Stopped
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	c.ExitCode = &code
	if e := r.Store.Save(c); e != nil {
		return 0, e
	}
	if e := r.Cgroups.Remove(c.ID); e != nil {
		return 0, e
	}
	return 0, err
}

func (r *Runtime) openLog(id string) (*os.File, error) {
	dir := filepath.Join(r.Store.Dir, "logs")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	path := filepath.Join(dir, id+".log")
	if info, e := os.Stat(path); e == nil && info.Size() > 10<<20 {
		_ = os.Remove(path + ".1")
		if e = os.Rename(path, path+".1"); e != nil {
			return nil, e
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
}
func (r *Runtime) Logs(id string) (string, error) {
	c, e := r.Store.Get(id)
	if e != nil {
		return "", e
	}
	base := filepath.Join(r.Store.Dir, "logs", c.ID+".log")
	var b []byte
	for _, path := range []string{base + ".1", base} {
		part, er := os.ReadFile(path)
		if os.IsNotExist(er) {
			continue
		}
		if er != nil {
			return "", er
		}
		b = append(b, part...)
	}
	if len(b) > 1<<20 {
		b = b[len(b)-(1<<20):]
	}
	return string(b), nil
}

// Exec runs a command inside a running container's namespaces and rootfs. It
// relies on util-linux nsenter and is intended for an operator-controlled
// local runtime, not as a security boundary for untrusted workloads.
func (r *Runtime) Exec(ctx context.Context, id string, command []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(command) == 0 {
		return errors.New("command is required")
	}
	c, err := r.Store.Get(id)
	if err != nil {
		return err
	}
	c = r.Reconcile(c)
	if c.State != model.Running || c.PID <= 0 || !alive(c.PID) {
		return errors.New("container is not running")
	}
	nsenter, err := exec.LookPath("nsenter")
	if err != nil {
		return errors.New("container exec requires util-linux nsenter on the Linux host")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exeFile, err := os.Open(exe)
	if err != nil {
		return fmt.Errorf("open ForgeBox executable for namespace exec: %w", err)
	}
	defer exeFile.Close()
	childGate, parentGate, err := os.Pipe()
	if err != nil {
		return err
	}
	// util-linux nsenter automatically forks when entering a PID namespace;
	// `--fork` is not an option in current util-linux releases.
	args := []string{"--target", strconv.Itoa(c.PID), "--user", "--mount", "--uts", "--ipc", "--net", "--pid", "--root", "--wd=/", "--", "/proc/self/fd/3", "--internal-exec-mapped", strings.Join(c.SeccompDeny, ","), c.Hostname}
	args = append(args, command...)
	cmd := exec.Command(nsenter, args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.ExtraFiles = []*os.File{exeFile, childGate}
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "TERM=" + os.Getenv("TERM")}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		childGate.Close()
		parentGate.Close()
		return fmt.Errorf("start namespace exec helper: %w", err)
	}
	_ = childGate.Close()
	if err = r.Cgroups.Attach(c.ID, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = parentGate.Close()
		_ = cmd.Wait()
		return fmt.Errorf("attach exec helper to container cgroup: %w", err)
	}
	if _, err = parentGate.Write([]byte{1}); err != nil {
		_ = cmd.Process.Kill()
		_ = parentGate.Close()
		_ = cmd.Wait()
		return fmt.Errorf("release namespace exec helper: %w", err)
	}
	_ = parentGate.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var terminalSignals chan os.Signal
	if file, ok := stdin.(*os.File); ok {
		if info, e := file.Stat(); e == nil && info.Mode()&os.ModeCharDevice != 0 {
			terminalSignals = make(chan os.Signal, 8)
			signal.Notify(terminalSignals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
			defer signal.Stop(terminalSignals)
		}
	}
	for {
		select {
		case err = <-done:
			return err
		case sig := <-terminalSignals:
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(-cmd.Process.Pid, s)
			}
		case <-ctx.Done():
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			timer := time.NewTimer(3 * time.Second)
			select {
			case <-done:
			case <-timer.C:
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				<-done
			}
			timer.Stop()
			return ctx.Err()
		}
	}
}

// ExecInitMapped runs after util-linux nsenter has joined the namespaces and
// changed root. The helper binary is passed through an inherited file handle,
// so it remains executable even when it is absent from the container rootfs.
func (r *Runtime) ExecInitMapped(deny []string, hostname string, command []string) error {
	gate := os.NewFile(uintptr(4), "forgebox-exec-gate")
	if gate == nil {
		return errors.New("exec start gate is missing")
	}
	defer gate.Close()
	var release [1]byte
	if _, err := io.ReadFull(gate, release[:]); err != nil {
		return fmt.Errorf("wait for cgroup attachment: %w", err)
	}
	if len(command) == 0 {
		return errors.New("command is required")
	}
	if err := os.Chdir("/"); err != nil {
		return fmt.Errorf("set container working directory: %w", err)
	}
	if err := security.Apply(deny); err != nil {
		return fmt.Errorf("apply container security profile: %w", err)
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/tmp", "HOSTNAME=" + hostname, "TERM=" + os.Getenv("TERM")}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start command in container: %w", err)
	}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(signals)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case err := <-done:
			return err
		case sig := <-signals:
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(-cmd.Process.Pid, s)
				if s == syscall.SIGTERM {
					go func(pid int) { time.Sleep(2 * time.Second); _ = syscall.Kill(-pid, syscall.SIGKILL) }(cmd.Process.Pid)
				}
			}
		}
	}
}

func (r *Runtime) waitDetached(started model.Container, proc *exec.Cmd) {
	err := proc.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	c, e := r.Store.Get(started.ID)
	if e == nil {
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else {
				code = 1
			}
		}
		if c.PID == started.PID {
			c.PID = 0
			c.State = model.Stopped
		}
		c.ExitCode = &code
		_ = r.Store.Save(c)
	}
	_ = r.Cgroups.Kill(started.ID)
	_ = r.Cgroups.Remove(started.ID)
}

// namespaceHostIDs keeps container root mapped to the invoking user's real
// identity. When ForgeBox is launched directly as WSL root, use the nearest
// non-root owner on the executable path so the child can traverse a private
// home directory such as /home/visio (root in an unprivileged user namespace
// has no host CAP_DAC_OVERRIDE).
func namespaceHostIDs(exe string) (int, int) {
	uid, gid := os.Getuid(), os.Getgid()
	if uid != 0 || os.Geteuid() != 0 {
		return uid, gid
	}
	for path := exe; path != "." && path != "/"; path = filepath.Dir(path) {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if ok && stat.Uid != 0 {
			return int(stat.Uid), int(stat.Gid)
		}
	}
	return uid, gid
}

func (r *Runtime) Init(command []string) error {
	gate := os.NewFile(uintptr(3), "forgebox-start-gate")
	if gate == nil {
		return errors.New("runtime start gate is missing")
	}
	defer gate.Close()
	var c model.Container
	if err := json.NewDecoder(gate).Decode(&c); err != nil {
		return fmt.Errorf("read mapped container config: %w", err)
	}
	if err := gate.Close(); err != nil {
		return fmt.Errorf("close runtime start gate: %w", err)
	}
	ready := os.NewFile(uintptr(4), "forgebox-ready-gate")
	if ready == nil {
		return errors.New("runtime readiness gate is missing")
	}
	defer ready.Close()
	return r.initMapped(c, ready)
}

func (r *Runtime) initMapped(c model.Container, ready io.Writer) error {
	var err error
	command := c.Command
	root := c.RootFS
	if err := makeMountPropagationPrivate(); err != nil {
		return fmt.Errorf("make mount propagation private: %w", err)
	}
	if err = bindRootFS(root); err != nil {
		return fmt.Errorf("bind rootfs: %w", err)
	}
	old := filepath.Join(root, ".forgebox-oldroot")
	if _, e := os.Lstat(old); e == nil {
		return errors.New("rootfs contains reserved path /.forgebox-oldroot")
	}
	if err = os.Mkdir(old, 0700); err != nil {
		return err
	}
	if err = syscall.Chdir(root); err != nil {
		return err
	}
	if err = pivotRoot(".", ".forgebox-oldroot"); err != nil {
		return fmt.Errorf("pivot_root: %w", err)
	}
	if err = os.Chdir("/"); err != nil {
		return err
	}
	if err = syscall.Unmount("/.forgebox-oldroot", syscall.MNT_DETACH); err != nil {
		return fmt.Errorf("detach old root: %w", err)
	}
	_ = os.Remove("/.forgebox-oldroot")
	if err = syscall.Sethostname([]byte(c.Hostname)); err != nil {
		return fmt.Errorf("set hostname: %w", err)
	}
	procPath := "/proc"
	if fi, e := os.Lstat(procPath); os.IsNotExist(e) {
		if err = os.Mkdir(procPath, 0555); err != nil {
			return err
		}
	} else if e != nil {
		return e
	} else if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return errors.New("rootfs /proc must be a real directory")
	}
	if err = mountContainerProc(); err != nil {
		return fmt.Errorf("mount container /proc: %w", err)
	}
	if len(command) == 0 {
		return errors.New("missing container command")
	}
	if strings.Contains(command[0], "/") && !filepath.IsAbs(command[0]) {
		return errors.New("relative executable paths are not supported")
	}
	containerPath := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	_ = os.Setenv("PATH", containerPath)
	if !filepath.IsAbs(command[0]) {
		resolved, e := exec.LookPath(command[0])
		if e != nil {
			return fmt.Errorf("find executable in container PATH: %w", e)
		}
		command[0] = resolved
	}
	env := []string{"PATH=" + containerPath, "HOME=/tmp", "HOSTNAME=" + c.Hostname}
	if err = security.Apply(c.SeccompDeny); err != nil {
		return fmt.Errorf("apply container security profile: %w", err)
	}
	// Execute the workload directly from its rootfs. Re-executing ForgeBox via
	// /proc/self/exe after pivot_root resolves against the container's /proc
	// and fails when ForgeBox itself is not installed in the rootfs.
	proc := exec.Command(command[0], command[1:]...)
	proc.Stdin = os.Stdin
	proc.Stdout = os.Stdout
	proc.Stderr = os.Stderr
	proc.Env = env
	proc.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = proc.Start(); err != nil {
		return fmt.Errorf("start container command: %w", err)
	}
	if _, err = ready.Write([]byte{1}); err != nil {
		_ = proc.Process.Kill()
		_ = proc.Wait()
		return fmt.Errorf("report container readiness: %w", err)
	}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT)
	done := make(chan error, 1)
	go func() { done <- waitContainerProcess(proc.Process.Pid) }()
	var commandErr error
	for {
		select {
		case commandErr = <-done:
			goto finished
		case sig := <-signals:
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(-proc.Process.Pid, s)
			}
		}
	}
finished:
	signal.Stop(signals)
	_ = proc.Process.Release()
	killNamespaceProcesses(syscall.SIGTERM)
	time.Sleep(100 * time.Millisecond)
	killNamespaceProcesses(syscall.SIGKILL)
	reapOrphans()
	return commandErr
}

type workloadExitError int

func (e workloadExitError) Error() string {
	return fmt.Sprintf("container command exited with status %d", int(e))
}
func (e workloadExitError) ExitCode() int { return int(e) }
func waitContainerProcess(target int) error {
	for {
		var status syscall.WaitStatus
		pid, e := syscall.Wait4(-1, &status, 0, nil)
		if e == syscall.EINTR {
			continue
		}
		if e != nil {
			return fmt.Errorf("wait for container child: %w", e)
		}
		if pid != target {
			continue
		}
		if status.Exited() {
			code := status.ExitStatus()
			if code != 0 {
				return workloadExitError(code)
			}
			return nil
		}
		if status.Signaled() {
			return workloadExitError(128 + int(status.Signal()))
		}
	}
}
func killNamespaceProcesses(sig syscall.Signal) {
	entries, e := os.ReadDir("/proc")
	if e != nil {
		return
	}
	for _, entry := range entries {
		pid, e := strconv.Atoi(entry.Name())
		if e == nil && pid > 1 {
			_ = syscall.Kill(pid, sig)
		}
	}
}
func reapOrphans() {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var status syscall.WaitStatus
		pid, e := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		if pid > 0 {
			continue
		}
		if e == syscall.ECHILD {
			return
		}
		if e != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (r *Runtime) Stop(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, e := r.Store.Get(id)
	if e != nil {
		return e
	}
	c = r.reconcileLocked(c)
	if c.State != model.Running || c.PID <= 0 {
		return errors.New("container is not running")
	}
	p, e := os.FindProcess(c.PID)
	if e != nil {
		return e
	}
	if e = p.Signal(syscall.SIGTERM); e != nil && !errors.Is(e, syscall.ESRCH) {
		return e
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !alive(c.PID) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if alive(c.PID) {
		_ = p.Kill()
	}
	if e = r.Cgroups.Kill(c.ID); e != nil && !errors.Is(e, os.ErrNotExist) {
		return fmt.Errorf("terminate remaining cgroup processes: %w", e)
	}
	c.PID = 0
	c.State = model.Stopped
	if e = r.Store.Save(c); e != nil {
		return e
	}
	return r.Cgroups.Remove(c.ID)
}
func (r *Runtime) Stats(id string) (model.Stats, error) {
	c, e := r.Store.Get(id)
	if e != nil {
		return model.Stats{}, e
	}
	return r.Cgroups.Stats(c.ID)
}
func (r *Runtime) Delete(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, e := r.Store.Get(id)
	if e != nil {
		return e
	}
	c = r.reconcileLocked(c)
	if e = r.Store.Delete(c.ID); e != nil {
		return e
	}
	for _, path := range []string{filepath.Join(r.Store.Dir, "logs", c.ID+".log"), filepath.Join(r.Store.Dir, "logs", c.ID+".log.1")} {
		if e = os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
			return fmt.Errorf("remove container log: %w", e)
		}
	}
	return nil
}
func (r *Runtime) Reconcile(c model.Container) model.Container {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reconcileLocked(c)
}
func (r *Runtime) reconcileLocked(c model.Container) model.Container {
	if c.State == model.Running && !alive(c.PID) {
		c.State = model.Stopped
		c.PID = 0
		_ = r.Store.Save(c)
		_ = r.Cgroups.Kill(c.ID)
		_ = r.Cgroups.Remove(c.ID)
	}
	return c
}
func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	stat, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if e == nil {
		if end := bytes.LastIndexByte(stat, ')'); end >= 0 {
			fields := strings.Fields(string(stat[end+1:]))
			if len(fields) > 0 && (fields[0] == "Z" || fields[0] == "X") {
				return false
			}
		}
	}
	return true
}
func validateLimits(l model.Limits) error {
	if l.MemoryBytes < 0 || l.CPUPercent < 0 || l.CPUPercent > 10000 || l.Pids < 0 {
		return errors.New("limits must be non-negative (CPU percent max 10000)")
	}
	return nil
}
func pivotRoot(newRoot, putOld string) error {
	n, e := syscall.BytePtrFromString(newRoot)
	if e != nil {
		return e
	}
	o, e := syscall.BytePtrFromString(putOld)
	if e != nil {
		return e
	}
	_, _, errno := syscall.Syscall(syscall.SYS_PIVOT_ROOT, uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(o)), 0)
	goruntime.KeepAlive(n)
	goruntime.KeepAlive(o)
	if errno != 0 {
		return errno
	}
	return nil
}

// WSL's mount compatibility layer accepts the propagation change through
// util-linux even when the equivalent in-process mount syscall returns EPERM.
func makeMountPropagationPrivate() error {
	source, e := syscall.BytePtrFromString("none")
	if e != nil {
		return e
	}
	target, e := syscall.BytePtrFromString("/")
	if e != nil {
		return e
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_MOUNT, uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(target)), 0, uintptr(syscall.MS_REC|syscall.MS_PRIVATE), 0, 0)
	goruntime.KeepAlive(source)
	goruntime.KeepAlive(target)
	if errno == 0 {
		return nil
	}
	if errno != syscall.EPERM {
		return errno
	}
	cmd := exec.Command("mount", "--make-rprivate", "/")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("mount syscall: %w; util-linux mount fallback: %v: %s", errno, err, strings.TrimSpace(string(out)))
	}
	return nil
}
func bindRootFS(root string) error {
	if err := syscall.Mount(root, root, "", syscall.MS_BIND, ""); err == nil {
		return nil
	} else if !errors.Is(err, syscall.EPERM) {
		return err
	}
	cmd := exec.Command("mount", "--bind", root, root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("bind syscall denied; util-linux mount fallback: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
func mountContainerProc() error {
	flags := uintptr(syscall.MS_NOSUID | syscall.MS_NODEV | syscall.MS_NOEXEC)
	if err := syscall.Mount("proc", "/proc", "proc", flags, ""); err == nil {
		return nil
	} else if !errors.Is(err, syscall.EPERM) {
		return err
	}
	cmd := exec.Command("mount", "-t", "proc", "-o", "nosuid,nodev,noexec", "proc", "/proc")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("proc mount syscall denied; util-linux fallback: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
