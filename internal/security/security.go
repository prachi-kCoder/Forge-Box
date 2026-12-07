package security

import (
	"errors"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

const (
	prSetSecurebits=28
	prSetNoNewPrivs=38
	seccompSetModeFilter=1
	seccompFilterTSYNC=1
	seccompRetKillProcess=0x80000000
	seccompRetErrno=0x00050000
	seccompRetAllow=0x7fff0000
	capVersion3=0x20080522
	secbitsNoroot=1
	secbitsNorootLocked=2
)

type capHeader struct{Version uint32; PID int32}
type capData struct{Effective,Permitted,Inheritable uint32}
type sockFilter struct{Code uint16; JT,JF uint8; K uint32}
type sockFprog struct{Len uint16; Filter *sockFilter}

var syscallNumbers=map[string]map[string]uint32{
	"amd64":{"ptrace":101,"mount":165,"umount2":166,"reboot":169,"init_module":175,"delete_module":176,"quotactl":179,"kexec_load":246,"add_key":248,"request_key":249,"keyctl":250,"perf_event_open":298,"open_by_handle_at":304,"setns":308,"finit_module":313,"bpf":321,"userfaultfd":323,"unshare":272,"io_uring_setup":425,"io_uring_enter":426,"io_uring_register":427,"open_tree":428,"move_mount":429,"fsopen":430,"fsconfig":431,"fsmount":432,"fspick":433,"mount_setattr":442,"pivot_root":155,"capset":126,"setuid":105,"setgid":106,"setresuid":117,"setresgid":119,"socket":41,"connect":42,"accept":43,"bind":49,"listen":50,"socketpair":53,"sendto":44,"recvfrom":45},
	"arm64":{"ptrace":117,"mount":40,"umount2":39,"reboot":142,"init_module":105,"delete_module":106,"quotactl":60,"kexec_load":104,"add_key":217,"request_key":218,"keyctl":219,"perf_event_open":241,"open_by_handle_at":265,"setns":268,"finit_module":273,"bpf":280,"userfaultfd":282,"unshare":97,"io_uring_setup":425,"io_uring_enter":426,"io_uring_register":427,"open_tree":428,"move_mount":429,"fsopen":430,"fsconfig":431,"fsmount":432,"fspick":433,"mount_setattr":442,"pivot_root":41,"capset":91,"setuid":146,"setgid":144,"setresuid":147,"setresgid":149,"socket":198,"connect":203,"accept":202,"bind":200,"listen":201,"socketpair":199,"sendto":206,"recvfrom":207},
}

var defaultDeny=[]string{"ptrace","mount","umount2","reboot","init_module","delete_module","quotactl","kexec_load","add_key","request_key","keyctl","perf_event_open","open_by_handle_at","setns","finit_module","bpf","userfaultfd","unshare","io_uring_setup","io_uring_enter","io_uring_register","open_tree","move_mount","fsopen","fsconfig","fsmount","fspick","mount_setattr","pivot_root","capset","setuid","setgid","setresuid","setresgid"}

// Validate checks optional additional syscall denials.
func Validate(extra []string)error{known:=syscallNumbers[runtime.GOARCH];if known==nil{return fmt.Errorf("seccomp profile does not support architecture %s",runtime.GOARCH)};seen:=map[string]bool{};for _,name:=range extra{name=strings.TrimSpace(name);if name==""{return errors.New("seccomp syscall names cannot be empty")};if _,ok:=known[name];!ok{return fmt.Errorf("unknown or unsupported seccomp syscall %q",name)};if seen[name]{return fmt.Errorf("duplicate seccomp syscall %q",name)};seen[name]=true};return nil}

// Apply removes capabilities from the calling OS thread, prevents privilege
// gains, and installs a process-wide restrictive filter tree.
func Apply(extra []string)error{
	if e:=Validate(extra);e!=nil{return e}
	if e:=DropCurrentThread();e!=nil{return e}
	filter,e:=buildFilter(extra);if e!=nil{return e};program:=sockFprog{Len:uint16(len(filter)),Filter:&filter[0]}
	nr,e:=seccompSyscallNumber();if e!=nil{return e};ret,_,errno:=syscall.Syscall6(nr,seccompSetModeFilter,seccompFilterTSYNC,uintptr(unsafe.Pointer(&program)),0,0,0);runtime.KeepAlive(filter);runtime.KeepAlive(&program);if errno!=0{return fmt.Errorf("install synchronized seccomp filter: %w",errno)};if ret!=0{return fmt.Errorf("seccomp filter synchronization failed at thread %d",ret)}
	return nil
}

// DropCurrentThread prepares the calling OS thread for starting a workload.
// The caller remains pinned so its child inherits the reduced capability set.
func DropCurrentThread()error{
	runtime.LockOSThread()
	if e:=prctl(prSetSecurebits,secbitsNoroot|secbitsNorootLocked,0);e!=nil{return fmt.Errorf("lock root capability semantics: %w",e)}
	for cap:=uintptr(0);cap<64;cap++{e:=prctl(24,cap,0);if e==syscall.EINVAL{break};if e!=nil{return fmt.Errorf("drop capability %d from bounding set: %w",cap,e)}}
	if e:=prctl(47,4,0);e!=nil&&e!=syscall.EINVAL{return fmt.Errorf("clear ambient capabilities: %w",e)}
	h:=capHeader{Version:capVersion3};d:=[2]capData{}
	_,_,errno:=syscall.Syscall(syscall.SYS_CAPSET,uintptr(unsafe.Pointer(&h)),uintptr(unsafe.Pointer(&d[0])),0);if errno!=0{return fmt.Errorf("clear effective and permitted capabilities: %w",errno)}
	if e:=prctl(prSetNoNewPrivs,1,0);e!=nil{return fmt.Errorf("set no_new_privs: %w",e)}
	return nil
}

func buildFilter(extra []string)([]sockFilter,error){if e:=Validate(extra);e!=nil{return nil,e};var arch uint32;switch runtime.GOARCH{case "amd64":arch=0xc000003e;case "arm64":arch=0xc00000b7;default:return nil,fmt.Errorf("unsupported seccomp architecture %s",runtime.GOARCH)}
	f:=[]sockFilter{{Code:0x20,K:4},{Code:0x15,JT:1,K:arch},{Code:0x06,K:seccompRetKillProcess},{Code:0x20,K:0}}
	if runtime.GOARCH=="amd64"{f=append(f,sockFilter{Code:0x45,JF:1,K:0x40000000},sockFilter{Code:0x06,K:seccompRetKillProcess})}
	set:=map[string]bool{};for _,n:=range defaultDeny{set[n]=true};for _,n:=range extra{set[strings.TrimSpace(n)]=true};names:=make([]string,0,len(set));for n:=range set{names=append(names,n)};sort.Strings(names)
	for _,name:=range names{nr,ok:=syscallNumbers[runtime.GOARCH][name];if !ok{return nil,fmt.Errorf("no syscall number for %s on %s",name,runtime.GOARCH)};f=append(f,sockFilter{Code:0x15,JF:1,K:nr},sockFilter{Code:0x06,K:seccompRetErrno|uint32(syscall.EPERM)})}
	f=append(f,sockFilter{Code:0x06,K:seccompRetAllow});return f,nil
}

func prctl(option, arg2, arg3 uintptr)error{_,_,e:=syscall.Syscall6(syscall.SYS_PRCTL,option,arg2,arg3,0,0,0);if e!=0{return e};return nil}
func seccompSyscallNumber()(uintptr,error){switch runtime.GOARCH{case "amd64":return 317,nil;case "arm64":return 277,nil;default:return 0,fmt.Errorf("seccomp syscall number unavailable for %s",runtime.GOARCH)}}
