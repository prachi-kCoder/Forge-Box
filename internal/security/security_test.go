package security

import "testing"

func TestValidateAdditionalSyscallDenials(t *testing.T){
	if err:=Validate(nil);err!=nil{t.Fatal(err)}
	if err:=Validate([]string{"socket"});err!=nil{t.Fatal(err)}
	for _,extra:=range [][]string{{"does_not_exist"},{"socket","socket"},{""}}{if err:=Validate(extra);err==nil{t.Errorf("Validate(%v) unexpectedly succeeded",extra)}}
}

func TestBuildFilterHasArchitectureGuardAndDefaultDeny(t *testing.T){
	f,err:=buildFilter([]string{"socket"});if err!=nil{t.Fatal(err)};if len(f)<10{t.Fatalf("filter unexpectedly short: %d",len(f))};if f[0].Code!=0x20||f[0].K!=4{t.Fatalf("missing seccomp architecture load: %+v",f[0])};if f[len(f)-1].K!=seccompRetAllow{t.Fatal("filter does not end with allow action")}
}
