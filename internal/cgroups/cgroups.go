package cgroups

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/forgebox/forgebox/internal/model"
)

type Manager struct { Root string }
func New(root string)*Manager{return &Manager{Root:root}}
func(m *Manager)group(id string)string{return filepath.Join(m.Root,"container-"+id)}
func(m *Manager)Create(id string,l model.Limits)error{
	if !validID(id){return errors.New("invalid container ID")}
	if _,e:=os.Stat("/sys/fs/cgroup/cgroup.controllers");e!=nil{return errors.New("cgroups v2 is not mounted at /sys/fs/cgroup")}
	if e:=os.MkdirAll(m.Root,0755);e!=nil{return fmt.Errorf("create cgroup parent (root privileges or delegated subtree required): %w",e)}
	if e:=os.WriteFile(filepath.Join(m.Root,"cgroup.subtree_control"),[]byte("+cpu +memory +pids"),0644);e!=nil{return fmt.Errorf("enable cgroup controllers in delegated subtree: %w",e)}
	if e:=os.Mkdir(m.group(id),0755);e!=nil{return fmt.Errorf("create container cgroup: %w",e)}
	write:=func(name,value string)error{if e:=os.WriteFile(filepath.Join(m.group(id),name),[]byte(value),0644);e!=nil{_=os.Remove(m.group(id));return fmt.Errorf("configure %s: %w",name,e)};return nil}
	if l.MemoryBytes>0 {if e:=write("memory.max",strconv.FormatInt(l.MemoryBytes,10));e!=nil{return e}}
	if l.CPUPercent>0 {quota:=int64(l.CPUPercent)*1000;if e:=write("cpu.max",fmt.Sprintf("%d 100000",quota));e!=nil{return e}}
	if l.Pids>0 {if e:=write("pids.max",strconv.Itoa(l.Pids));e!=nil{return e}}
	return nil
}
func(m *Manager)Attach(id string,pid int)error{if !validID(id)||pid<=0{return errors.New("invalid cgroup process attachment")};return os.WriteFile(filepath.Join(m.group(id),"cgroup.procs"),[]byte(strconv.Itoa(pid)),0644)}
func(m *Manager)Kill(id string)error{if !validID(id){return errors.New("invalid container ID")};if e:=os.WriteFile(filepath.Join(m.group(id),"cgroup.kill"),[]byte("1"),0644);e==nil{return nil};b,e:=os.ReadFile(filepath.Join(m.group(id),"cgroup.procs"));if e!=nil{return e};var first error;for _,line:=range strings.Fields(string(b)){pid,er:=strconv.Atoi(line);if er==nil{if er=syscall.Kill(pid,syscall.SIGKILL);er!=nil&&er!=syscall.ESRCH&&first==nil{first=er}}};return first}
func(m *Manager)Remove(id string)error{if !validID(id){return errors.New("invalid container ID")};d:=m.group(id);deadline:=time.Now().Add(5*time.Second);for time.Now().Before(deadline){b,e:=os.ReadFile(filepath.Join(d,"cgroup.events"));if os.IsNotExist(e){return nil};if e!=nil{return e};populated:=false;for _,line:=range strings.Split(string(b),"\n"){f:=strings.Fields(line);if len(f)==2&&f[0]=="populated"{populated=f[1]!="0"}};if !populated{break};time.Sleep(50*time.Millisecond)};if time.Now().After(deadline){return errors.New("timed out waiting for cgroup processes to exit")};e:=os.Remove(d);if os.IsNotExist(e){return nil};return e}

func(m *Manager)Stats(id string)(model.Stats,error){
	if !validID(id){return model.Stats{},errors.New("invalid container ID")}
	d:=m.group(id)
	if _,e:=os.Stat(d);e!=nil{return model.Stats{},e};var s model.Stats
	read:=func(n string)(string,error){b,e:=os.ReadFile(filepath.Join(d,n));if e!=nil{return "",fmt.Errorf("read cgroup %s: %w",n,e)};return strings.TrimSpace(string(b)),nil}
	v,e:=read("memory.current");if e!=nil{return s,e};s.MemoryCurrent,e=strconv.ParseInt(v,10,64);if e!=nil{return s,e}
	s.MemoryMax,e=read("memory.max");if e!=nil{return s,e}
	v,e=read("pids.current");if e!=nil{return s,e};s.PidsCurrent,e=strconv.ParseInt(v,10,64);if e!=nil{return s,e}
	s.PidsMax,e=read("pids.max");if e!=nil{return s,e}
	f,e:=os.Open(filepath.Join(d,"cpu.stat"));if e!=nil{return s,fmt.Errorf("read cgroup cpu.stat: %w",e)};defer f.Close();sc:=bufio.NewScanner(f);foundCPU:=false;for sc.Scan(){p:=strings.Fields(sc.Text());if len(p)==2&&p[0]=="usage_usec"{s.CPUUsageUsec,e=strconv.ParseUint(p[1],10,64);if e!=nil{return s,e};foundCPU=true}};if e=sc.Err();e!=nil{return s,e};if !foundCPU{return s,errors.New("cpu.stat is missing usage_usec")}
	return s,nil
}
func validID(id string)bool{if len(id)!=16{return false};_,e:=hex.DecodeString(id);return e==nil}
