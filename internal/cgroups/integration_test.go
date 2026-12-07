package cgroups

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/forgebox/forgebox/internal/model"
)

// This opt-in integration test writes only under an explicitly supplied
// delegated cgroup v2 subtree. It is skipped during ordinary unprivileged tests.
func TestCgroupResourceLimitsIntegration(t *testing.T) {
	root:=os.Getenv("FORGEBOX_CGROUP_TEST_ROOT")
	if root==""{t.Skip("set FORGEBOX_CGROUP_TEST_ROOT to an operator-delegated cgroup v2 subtree")}
	idBytes:=make([]byte,8);if _,err:=rand.Read(idBytes);err!=nil{t.Fatal(err)};id:=hex.EncodeToString(idBytes)
	m:=New(root);limits:=model.Limits{MemoryBytes:64<<20,CPUPercent:50,Pids:16}
	if err:=m.Create(id,limits);err!=nil{t.Fatal(err)}
	defer func(){_ = m.Kill(id);_ = m.Remove(id)}()
	base:=m.group(id)
	for name,want:=range map[string]string{"memory.max":"67108864","cpu.max":"50000 100000","pids.max":"16"}{b,err:=os.ReadFile(filepath.Join(base,name));if err!=nil{t.Fatal(err)};if got:=strings.TrimSpace(string(b));got!=want{t.Errorf("%s=%q, want %q",name,got,want)}}
	if _,err:=m.Stats(id);err!=nil{t.Fatalf("read actual cgroup counters: %v",err)}
}
