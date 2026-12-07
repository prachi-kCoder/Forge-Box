package runtime

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// childSupervisor is the sole wait4 caller in the PID namespace. It dispatches
// exit status to direct-child waiters and reaps adopted orphan processes.
type childSupervisor struct {
	mu sync.Mutex
	waiters map[int]chan error
}

func newChildSupervisor()*childSupervisor{return &childSupervisor{waiters:make(map[int]chan error)}}

func(s *childSupervisor)Start(cmd *exec.Cmd)(int,<-chan error,error){
	s.mu.Lock();defer s.mu.Unlock()
	if err:=cmd.Start();err!=nil{return 0,nil,err}
	done:=make(chan error,1);pid:=cmd.Process.Pid;s.waiters[pid]=done;return pid,done,nil
}

func(s *childSupervisor)Run(){
	for{var status syscall.WaitStatus;pid,err:=syscall.Wait4(-1,&status,syscall.WNOHANG,nil)
		if pid>0{s.mu.Lock();done:=s.waiters[pid];delete(s.waiters,pid);s.mu.Unlock();if done!=nil{done<-statusError(status)};continue}
		if err!=nil&&err!=syscall.ECHILD&&err!=syscall.EINTR{time.Sleep(20*time.Millisecond);continue}
		time.Sleep(5*time.Millisecond)
	}
}

func statusError(status syscall.WaitStatus)error{if status.Exited(){code:=status.ExitStatus();if code==0{return nil};return workloadExitError(code)};if status.Signaled(){return workloadExitError(128+int(status.Signal()))};return fmt.Errorf("container child ended with wait status %d",status)}
