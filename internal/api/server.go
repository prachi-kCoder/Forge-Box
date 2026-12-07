package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/forgebox/forgebox/internal/doctor"
	"github.com/forgebox/forgebox/internal/model"
	runtimebox "github.com/forgebox/forgebox/internal/runtime"
	"github.com/forgebox/forgebox/internal/store"
	"github.com/forgebox/forgebox/internal/webui"
)

type Server struct{rt *runtimebox.Runtime; st *store.Store}
func New(rt *runtimebox.Runtime,st *store.Store)http.Handler{s:=&Server{rt:rt,st:st};mux:=http.NewServeMux();mux.HandleFunc("/api/system",s.system);mux.HandleFunc("/api/containers",s.containers);mux.HandleFunc("/api/containers/",s.container);mux.HandleFunc("/containers",s.containers);mux.HandleFunc("/containers/",s.container);mux.HandleFunc("/",s.static);return localOnly(mux)}
func localOnly(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){peer,_,e:=net.SplitHostPort(r.RemoteAddr);if e!=nil||!net.ParseIP(peer).IsLoopback()||!isLoopbackHost(r.Host){http.Error(w,"loopback clients only",http.StatusForbidden);return};if r.Method=="POST"||r.Method=="DELETE"{if r.Header.Get("Sec-Fetch-Site")=="cross-site"{http.Error(w,"cross-site state changes are not allowed",http.StatusForbidden);return};if origin:=r.Header.Get("Origin");origin!=""{u,er:=url.Parse(origin);if er!=nil||!strings.EqualFold(u.Host,r.Host)||u.Scheme!="http"{http.Error(w,"same-origin requests only",http.StatusForbidden);return}}};next.ServeHTTP(w,r)})}
func isLoopbackHost(hostport string)bool{host,_,e:=net.SplitHostPort(hostport);if e!=nil{return false};if strings.EqualFold(host,"localhost"){return true};ip:=net.ParseIP(host);return ip!=nil&&ip.IsLoopback()}
func(s *Server)system(w http.ResponseWriter,r *http.Request){if r.Method!="GET"{method(w);return};jsonOut(w,doctor.Inspect())}
func(s *Server)containers(w http.ResponseWriter,r *http.Request){switch r.Method{case "GET":items,e:=s.st.List();if e!=nil{fail(w,e);return};for i:=range items{items[i]=s.rt.Reconcile(items[i])};jsonOut(w,items)
	case "POST":var in struct{Name string `json:"name"`;RootFS string `json:"rootfs"`;Command []string `json:"command"`;Limits model.Limits `json:"limits"`;SeccompDeny []string `json:"seccomp_deny"`};if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&in);e!=nil{http.Error(w,"invalid JSON request",400);return};c,e:=s.rt.Create(in.Name,in.RootFS,in.Command,in.Limits,in.SeccompDeny...);if e!=nil{http.Error(w,e.Error(),400);return};w.WriteHeader(http.StatusCreated);jsonOut(w,c)
	default:method(w)}}
func(s *Server)container(w http.ResponseWriter,r *http.Request){prefix:="/api/containers/";if strings.HasPrefix(r.URL.Path,"/containers/"){prefix="/containers/"};parts:=strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path,prefix),"/"),"/");if len(parts)==0||parts[0]==""{http.NotFound(w,r);return};id:=parts[0];c,e:=s.st.Get(id);if e!=nil{http.NotFound(w,r);return};c=s.rt.Reconcile(c)
	if len(parts)==1&&r.Method=="GET"{jsonOut(w,c);return};if len(parts)==1&&r.Method=="DELETE"{if e=s.rt.Delete(id);e!=nil{http.Error(w,e.Error(),409);return};w.WriteHeader(204);return}
	if len(parts)==2&&parts[1]=="stats"&&r.Method=="GET"{v,er:=s.rt.Stats(id);if er!=nil{fail(w,er);return};jsonOut(w,v);return}
	if len(parts)==2&&parts[1]=="logs"&&r.Method=="GET"{out,er:=s.rt.Logs(id);if er!=nil{fail(w,er);return};jsonOut(w,map[string]any{"content":out});return}
	if len(parts)==2&&parts[1]=="exec"&&r.Method=="POST"{s.exec(w,r,id);return}
	if len(parts)!=2||r.Method!="POST"{method(w);return};switch parts[1]{case "start":_,e=s.rt.Start(id,false);case "stop":e=s.rt.Stop(id);case "restart":if c.State==model.Running{e=s.rt.Stop(id)};if e==nil{_,e=s.rt.Start(id,false)};default:http.NotFound(w,r);return};if e!=nil{http.Error(w,e.Error(),409);return};c,_=s.st.Get(id);jsonOut(w,c)
}
func(s *Server)exec(w http.ResponseWriter,r *http.Request,id string){var in struct{Command string `json:"command"`};if e:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&in);e!=nil{http.Error(w,"invalid JSON request",400);return};if strings.TrimSpace(in.Command)==""{http.Error(w,"command is required",400);return};if len(in.Command)>12<<10{http.Error(w,"command is too long",413);return};ctx,cancel:=context.WithTimeout(r.Context(),30*time.Second);defer cancel();stdout,stderr:=&limitedBuffer{limit:256<<10},&limitedBuffer{limit:256<<10};err:=s.rt.Exec(ctx,id,[]string{"/bin/sh","-lc",in.Command},strings.NewReader(""),stdout,stderr);if errors.Is(ctx.Err(),context.DeadlineExceeded){http.Error(w,"command timed out after 30 seconds",http.StatusGatewayTimeout);return};code:=0;if err!=nil{var exitErr *exec.ExitError;var exitCode interface{ExitCode()int};if errors.As(err,&exitErr){code=exitErr.ExitCode()}else if errors.As(err,&exitCode){code=exitCode.ExitCode()}else{http.Error(w,err.Error(),http.StatusConflict);return}};jsonOut(w,map[string]any{"stdout":stdout.String(),"stderr":stderr.String(),"exit_code":code,"truncated":stdout.truncated||stderr.truncated})}
type limitedBuffer struct{bytes.Buffer;limit int;truncated bool}
func(b *limitedBuffer)Write(p []byte)(int,error){n:=len(p);remaining:=b.limit-b.Len();if remaining<=0{b.truncated=true;return n,nil};if len(p)>remaining{p=p[:remaining];b.truncated=true};_,_=b.Buffer.Write(p);return n,nil}
func(s *Server)static(w http.ResponseWriter,r *http.Request){if strings.HasPrefix(r.URL.Path,"/api/"){http.NotFound(w,r);return};name:=strings.TrimPrefix(r.URL.Path,"/");if name==""{name="index.html"};b,e:=webui.Files.ReadFile(name);if e!=nil{http.NotFound(w,r);return};switch name{case "style.css":w.Header().Set("Content-Type","text/css; charset=utf-8");case "app.js":w.Header().Set("Content-Type","text/javascript; charset=utf-8");default:w.Header().Set("Content-Type","text/html; charset=utf-8")};w.Header().Set("Cache-Control","no-store");_,_=w.Write(b)}
func jsonOut(w http.ResponseWriter,v any){w.Header().Set("Content-Type","application/json");_ = json.NewEncoder(w).Encode(v)}
func fail(w http.ResponseWriter,e error){status:=500;if errors.Is(e,os.ErrNotExist){status=404};http.Error(w,fmt.Sprintf("%v",e),status)}
func method(w http.ResponseWriter){w.Header().Set("Allow","GET, POST, DELETE");http.Error(w,"method not allowed",405)}
func Listen(addr string,h http.Handler)error{host,_,e:=net.SplitHostPort(addr);if e!=nil{return e};ip:=net.ParseIP(host);if host!="localhost"&&(ip==nil||!ip.IsLoopback()){return fmt.Errorf("refusing non-loopback dashboard bind address %q",addr)};srv:=&http.Server{Addr:addr,Handler:h,ReadHeaderTimeout:5*time.Second};return srv.ListenAndServe()}
