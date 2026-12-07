package namespace

import "testing"

func TestValidateMappings(t *testing.T){for _,tc:=range []struct{pid,uid,gid int;ok bool}{{1,1000,1000,true},{0,1000,1000,false},{1,-1,1000,false},{1,1000,-1,false}}{e:=ValidateMappings(tc.pid,tc.uid,tc.gid);if (e==nil)!=tc.ok{t.Errorf("ValidateMappings(%d,%d,%d) err=%v",tc.pid,tc.uid,tc.gid,e)}}}
