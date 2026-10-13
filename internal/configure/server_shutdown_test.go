package configure

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleShutdownPOST(t *testing.T) {
	t.Setenv("COFISWARM_LAUNCHER_STATE", t.TempDir())
	t.Cleanup(IsolateInferShutdown())
	s := NewServer()
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/configure/shutdown", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["ok"] != true {
		t.Fatalf("got %+v", got)
	}
	if _, ok := got["stopped"]; !ok {
		t.Fatalf("missing stopped: %+v", got)
	}
}

func TestHandleShutdownRejectsGET(t *testing.T) {
	s := NewServer()
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/configure/shutdown", nil))
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", rr.Code)
	}
}
