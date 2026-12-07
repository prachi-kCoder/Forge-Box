package api

import (
	"net/http/httptest"
	"testing"

	runtimebox "github.com/forgebox/forgebox/internal/runtime"
	"github.com/forgebox/forgebox/internal/store"
)

func TestAPIIsLoopbackOnly(t *testing.T){h:=New(runtimebox.New(store.New(t.TempDir())),store.New(t.TempDir()));
	local:=httptest.NewRequest("GET","/api/system",nil);local.RemoteAddr="127.0.0.1:1234";local.Host="127.0.0.1:8787";w:=httptest.NewRecorder();h.ServeHTTP(w,local);if w.Code!=200{t.Fatalf("loopback status=%d",w.Code)}
	remote:=httptest.NewRequest("GET","/api/system",nil);remote.RemoteAddr="192.0.2.10:1234";remote.Host="127.0.0.1:8787";w=httptest.NewRecorder();h.ServeHTTP(w,remote);if w.Code!=403{t.Fatalf("remote status=%d",w.Code)}
	cross:=httptest.NewRequest("POST","/api/containers",nil);cross.RemoteAddr="127.0.0.1:1234";cross.Host="127.0.0.1:8787";cross.Header.Set("Origin","http://attacker.example");w=httptest.NewRecorder();h.ServeHTTP(w,cross);if w.Code!=403{t.Fatalf("cross-origin status=%d",w.Code)}
}
