package doctor

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

type Report struct { OS string `json:"os"`; Kernel string `json:"kernel"`; Hostname string `json:"hostname"`; Architecture string `json:"architecture"`; CPUCount int `json:"cpu_count"`; CgroupV2 bool `json:"cgroup_v2"`; Controllers []string `json:"controllers"`; Namespaces map[string]bool `json:"namespaces"`; Root bool `json:"root"`; SysAdmin bool `json:"cap_sys_admin"`; NetworkAdmin bool `json:"cap_net_admin"`; Notes []string `json:"notes"` }
func Inspect()Report{
	r:=Report{OS:runtime.GOOS,Architecture:runtime.GOARCH,CPUCount:runtime.NumCPU(),Namespaces:map[string]bool{},Root:os.Geteuid()==0}
	if b,e:=os.ReadFile("/proc/sys/kernel/osrelease");e==nil{r.Kernel=strings.TrimSpace(string(b))};if b,e:=os.ReadFile("/etc/hostname");e==nil{r.Hostname=strings.TrimSpace(string(b))}
	if b,e:=os.ReadFile("/sys/fs/cgroup/cgroup.controllers");e==nil{r.CgroupV2=true;r.Controllers=strings.Fields(string(b))}
	if b,e:=os.ReadFile("/proc/self/status");e==nil{for _,line:=range strings.Split(string(b),"\n"){if strings.HasPrefix(line,"CapEff:"){if mask,er:=strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line,"CapEff:")),16,64);er==nil{r.NetworkAdmin=mask&(1<<12)!=0;r.SysAdmin=mask&(1<<21)!=0};break}}}
	for _,n:=range []string{"pid","uts","mnt","ipc","net","user"}{_,e:=os.Stat("/proc/self/ns/"+n);r.Namespaces[n]=e==nil}
	if r.OS!="linux"{r.Notes=append(r.Notes,"Container operations require Linux; this host report is informational.")}
	if !r.CgroupV2{r.Notes=append(r.Notes,"Unified cgroups v2 is unavailable or not mounted.")}
	if r.OS=="linux"&&!r.SysAdmin{r.Notes=append(r.Notes,"CAP_SYS_ADMIN is absent from the effective capability set; mount and namespace setup may be denied.")}
	if !r.Root{r.Notes=append(r.Notes,"Rootless operation depends on delegated cgroups and user namespace policy; privileged namespace setup may fail.")}
	if r.OS=="linux"&&strings.Contains(strings.ToLower(r.Kernel),"microsoft"){r.Notes=append(r.Notes,"WSL detected. Kernel features vary by WSL version and configuration; networking and cgroup delegation require separate validation.")}
	return r
}
