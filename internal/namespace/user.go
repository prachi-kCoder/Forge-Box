package namespace

import (
	"fmt"
	"syscall"
)

// ValidateMappings rejects impossible one-ID maps before process creation.
func ValidateMappings(pid,uid,gid int)error{if pid<=0||uid<0||gid<0{return fmt.Errorf("invalid user namespace mapping")};return nil}

// RootSysProcAttr asks Go's fork/exec implementation to write the UID/GID
// maps and hold the child behind its mapping pipe until those writes succeed.
// Credential then sets the mapped child to namespace root before its first
// exec, so a sudo-launched parent does not leave it with an unmapped euid.
func RootSysProcAttr(uid,gid int)(syscall.SysProcAttr,error){
	if err:=ValidateMappings(1,uid,gid);err!=nil{return syscall.SysProcAttr{},err}
	return syscall.SysProcAttr{
		UidMappings: []syscall.SysProcIDMap{{ContainerID:0,HostID:uid,Size:1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID:0,HostID:gid,Size:1}},
		GidMappingsEnableSetgroups:false,
		Credential:&syscall.Credential{Uid:0,Gid:0,NoSetGroups:true},
	},nil
}
