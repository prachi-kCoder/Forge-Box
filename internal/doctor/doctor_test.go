package doctor

import "testing"

func TestInspectReportsNamespaceKeys(t *testing.T){r:=Inspect();for _,k:=range []string{"pid","uts","mnt","ipc","net","user"}{if _,ok:=r.Namespaces[k];!ok{t.Errorf("missing namespace %q",k)}};if r.Architecture==""{t.Fatal("missing architecture")}}
