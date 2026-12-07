package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/forgebox/forgebox/internal/api"
	"github.com/forgebox/forgebox/internal/doctor"
	"github.com/forgebox/forgebox/internal/model"
	runtimebox "github.com/forgebox/forgebox/internal/runtime"
	"github.com/forgebox/forgebox/internal/security"
	"github.com/forgebox/forgebox/internal/store"
)

const version="0.1.0"
func Run(args []string)error{
	if len(args)>0&&args[0]=="--internal-init"{return runtimebox.New(defaultStore()).Init(args[1:])}
	if len(args)>0&&args[0]=="--internal-exec-mapped"{if len(args)<4{return errors.New("internal exec command is missing")};var deny []string;if args[1]!=""{deny=strings.Split(args[1],",")};return runtimebox.New(defaultStore()).ExecInitMapped(deny,args[2],args[3:])}
	if len(args)==0{return usage()};st:=defaultStore();rt:=runtimebox.New(st)
	switch args[0]{case "version":fmt.Println("forgebox",version);return nil
	case "doctor":b,_:=json.MarshalIndent(doctor.Inspect(),"","  ");fmt.Println(string(b));return nil
	case "run","create":fs:=flag.NewFlagSet(args[0],flag.ContinueOnError);name:=fs.String("name","","name");root:=fs.String("rootfs","","root filesystem directory");memory:=fs.String("memory","0","memory limit, e.g. 256m");cpu:=fs.Int("cpu",0,"CPU limit as percent (100 = one core)");pids:=fs.Int("pids",0,"maximum process count");deny:=fs.String("seccomp-deny","","additional denied syscall names, comma-separated");if e:=fs.Parse(args[1:]);e!=nil{return e};cmd:=fs.Args();if len(cmd)>0&&cmd[0]=="--"{cmd=cmd[1:]};mb,e:=parseBytes(*memory);if e!=nil{return e};var extra []string;for _,n:=range strings.Split(*deny,","){if strings.TrimSpace(n)!=""{extra=append(extra,strings.TrimSpace(n))}};if e=security.Validate(extra);e!=nil{return e};c,e:=rt.Create(*name,*root,cmd,model.Limits{MemoryBytes:mb,CPUPercent:*cpu,Pids:*pids},extra...);if e!=nil{return e};fmt.Printf("created %s (%s)\n",c.Name,c.ID);if args[0]=="run"{_,e=rt.Start(c.ID,true);return e};return nil
	case "start":if len(args)<2{return errors.New("usage: forgebox start NAME")};pid,e:=rt.Start(args[1],false);if e==nil{fmt.Printf("started %s (pid %d)\n",args[1],pid)};return e
	case "stop":if len(args)<2{return errors.New("usage: forgebox stop NAME")};return rt.Stop(args[1])
	case "restart":if len(args)<2{return errors.New("usage: forgebox restart NAME")};c,e:=st.Get(args[1]);if e!=nil{return e};if c.State==model.Running{if e=rt.Stop(args[1]);e!=nil{return e}};_,e=rt.Start(args[1],false);return e
	case "rm":if len(args)<2{return errors.New("usage: forgebox rm NAME")};return rt.Delete(args[1])
	case "ps":items,e:=st.List();if e!=nil{return e};fmt.Printf("%-16s %-20s %-10s %-8s %s\n","ID","NAME","STATE","PID","ROOTFS");for _,c:=range items{c=rt.Reconcile(c);fmt.Printf("%-16s %-20s %-10s %-8d %s\n",c.ID,c.Name,c.State,c.PID,c.RootFS)};return nil
	case "inspect":if len(args)<2{return errors.New("usage: forgebox inspect NAME")};c,e:=st.Get(args[1]);if e!=nil{return e};b,_:=json.MarshalIndent(c,"","  ");fmt.Println(string(b));return nil
	case "stats":if len(args)<2{return errors.New("usage: forgebox stats NAME")};v,e:=rt.Stats(args[1]);if e!=nil{return e};b,_:=json.MarshalIndent(v,"","  ");fmt.Println(string(b));return nil
	case "exec":if len(args)<3{return errors.New("usage: forgebox exec NAME -- COMMAND [ARGS...]")};command:=args[2:];if len(command)>0&&command[0]=="--"{command=command[1:]};if len(command)==0{return errors.New("usage: forgebox exec NAME -- COMMAND [ARGS...]")};return rt.Exec(context.Background(),args[1],command,os.Stdin,os.Stdout,os.Stderr)
	case "logs":if len(args)<2{return errors.New("usage: forgebox logs NAME")};out,e:=rt.Logs(args[1]);if e!=nil{return e};fmt.Print(out);return nil
	case "dashboard","serve":addr:="127.0.0.1:8787";if len(args)>1{addr=args[1]};if _,_,e:=net.SplitHostPort(addr);e!=nil{return e};return api.Listen(addr,api.New(rt,st))
	case "help","-h","--help":return usage()
	default:return fmt.Errorf("unknown command %q; run `forgebox help`",args[0])}
}
func usage()error{fmt.Print(`ForgeBox `+version+` — lightweight Linux container runtime

Usage:
  forgebox run --name NAME --rootfs DIR [--memory 256m] [--cpu 50] [--seccomp-deny socket] -- COMMAND [ARGS...]
  forgebox create --name NAME --rootfs DIR [limits] -- COMMAND [ARGS...]
  forgebox start|stop|restart|rm|inspect|stats NAME
  forgebox exec NAME -- COMMAND [ARGS...]
  forgebox ps
  forgebox dashboard [127.0.0.1:8787]
  forgebox doctor | version

Container execution requires Linux, cgroups v2 delegation and namespace privileges.
`);return nil}
func defaultStore()*store.Store{dir:=os.Getenv("FORGEBOX_STATE_DIR");if dir==""{if x,e:=os.UserConfigDir();e==nil{dir=filepath.Join(x,"forgebox","containers")}else{dir="./.forgebox"}};return store.New(dir)}
func parseBytes(s string)(int64,error){s=strings.TrimSpace(strings.ToLower(s));mult:=int64(1);for _,unit:=range []struct{suffix string;mult int64}{{"kb",1<<10},{"k",1<<10},{"mb",1<<20},{"m",1<<20},{"gb",1<<30},{"g",1<<30}}{if strings.HasSuffix(s,unit.suffix){mult=unit.mult;s=strings.TrimSuffix(s,unit.suffix);break}};n,e:=strconv.ParseInt(s,10,64);if e!=nil||n<0{return 0,fmt.Errorf("invalid memory limit")};if n>0&&mult>int64(^uint64(0)>>1)/n{return 0,fmt.Errorf("memory limit overflows")};return n*mult,nil}
