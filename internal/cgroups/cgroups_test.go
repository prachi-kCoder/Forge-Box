package cgroups

import "testing"

func TestRejectsInvalidIDsBeforeFilesystemAccess(t *testing.T){m:=New(t.TempDir());if err:=m.Remove("../../outside");err==nil{t.Fatal("invalid ID accepted")};if err:=m.Attach("bad",1);err==nil{t.Fatal("invalid ID accepted")};if _,err:=m.Stats("bad");err==nil{t.Fatal("invalid ID accepted")}}
