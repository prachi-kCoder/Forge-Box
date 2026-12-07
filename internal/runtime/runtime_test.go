package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/forgebox/forgebox/internal/model"
	"github.com/forgebox/forgebox/internal/store"
)

func TestCreateValidatesAndPersistsConfig(t *testing.T) {
	root:=t.TempDir(); s:=store.New(filepath.Join(t.TempDir(),"state")); r:=New(s)
	c,err:=r.Create("web",root,[]string{"/bin/sh"},model.Limits{MemoryBytes:256<<20,CPUPercent:50,Pids:32})
	if err!=nil{t.Fatal(err)}
	if c.State!=model.Created||c.RootFS!=root||c.Limits.MemoryBytes!=256<<20{t.Fatalf("unexpected container: %+v",c)}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	r:=New(store.New(t.TempDir())); root:=t.TempDir()
	for _,tc:=range []struct{name,root string;cmd []string;limits model.Limits}{{"../bad",root,[]string{"/bin/sh"},model.Limits{}},{"ok","",[]string{"/bin/sh"},model.Limits{}},{"ok",root,nil,model.Limits{}},{"ok",root,[]string{"/bin/sh"},model.Limits{CPUPercent:10001}}}{
		if _,err:=r.Create(tc.name,tc.root,tc.cmd,tc.limits);err==nil{t.Errorf("Create(%q) unexpectedly succeeded",tc.name)}
	}
}

func TestCreateResolvesRootSymlink(t *testing.T){
	base:=t.TempDir();root:=filepath.Join(base,"root");if err:=os.Mkdir(root,0700);err!=nil{t.Fatal(err)};link:=filepath.Join(base,"link");if err:=os.Symlink(root,link);err!=nil{t.Skipf("symlinks unavailable: %v",err)}
	r:=New(store.New(t.TempDir()));c,e:=r.Create("root",link,[]string{"/bin/sh"},model.Limits{});if e!=nil{t.Fatal(e)};if c.RootFS!=root{t.Fatalf("rootfs not canonicalized: %q",c.RootFS)}
}

func TestContainerLogsPersist(t *testing.T){s:=store.New(t.TempDir());r:=New(s);c,e:=s.Create(model.Container{Name:"logs",State:model.Created});if e!=nil{t.Fatal(e)};f,e:=r.openLog(c.ID);if e!=nil{t.Fatal(e)};if _,e=f.WriteString("runtime output\n");e!=nil{t.Fatal(e)};_=f.Close();out,e:=r.Logs(c.ID);if e!=nil{t.Fatal(e)};if out!="runtime output\n"{t.Fatalf("logs=%q",out)}}
