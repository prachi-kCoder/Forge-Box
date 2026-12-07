package store

import (
	"testing"
	"github.com/forgebox/forgebox/internal/model"
)

func TestCreateGetListDelete(t *testing.T){s:=New(t.TempDir());c,e:=s.Create(model.Container{Name:"unit",State:model.Created});if e!=nil{t.Fatal(e)};if len(c.ID)!=16{t.Fatalf("id length=%d",len(c.ID))};got,e:=s.Get("unit");if e!=nil||got.ID!=c.ID{t.Fatalf("get=%+v err=%v",got,e)};items,e:=s.List();if e!=nil||len(items)!=1{t.Fatalf("list=%d err=%v",len(items),e)};if e=s.Delete(c.ID);e!=nil{t.Fatal(e)};if _,e=s.Get(c.ID);e==nil{t.Fatal("expected missing record")}}
func TestDeleteRunningContainerRejected(t *testing.T){s:=New(t.TempDir());c,e:=s.Create(model.Container{Name:"busy",State:model.Running});if e!=nil{t.Fatal(e)};if e=s.Delete(c.ID);e==nil{t.Fatal("running record was deleted")}}
