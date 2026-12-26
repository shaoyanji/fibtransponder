package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	session "github.com/shaoyanji/fibtransponder/internal/session"
)

func resetSessions(t *testing.T) {
	t.Helper()
	reset := func() {
		sessionsMu.Lock()
		sessions = make(map[string]*lockedSession)
		sessionsMu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) session.SessionState {
	t.Helper()
	var s session.SessionState
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return s
}

func createSession(t *testing.T, h http.Handler, body string) session.SessionState {
	t.Helper()
	rec := do(h, "POST", "/api/sessions", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("create: status %d: %s", rec.Code, rec.Body.String())
	}
	s := decode(t, rec)
	if s.SessionID == "" {
		t.Fatal("empty sessionId")
	}
	return s
}

func TestCreateProcessGet(t *testing.T) {
	resetSessions(t)
	h := newRouter()

	s := createSession(t, h, `{"initial_bits":"1011"}`)
	if s.ProcessedBits != 4 {
		t.Fatalf("create processedBits = %d, want 4", s.ProcessedBits)
	}

	rec := do(h, "POST", "/api/sessions/"+s.SessionID+"/process", `{"bits":"110"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("process status %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec).ProcessedBits; got != 7 {
		t.Fatalf("process processedBits = %d, want 7", got)
	}

	rec = do(h, "GET", "/api/sessions/"+s.SessionID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status %d", rec.Code)
	}
	got := decode(t, rec)
	if got.SessionID != s.SessionID || got.ProcessedBits != 7 {
		t.Fatalf("get = %q/%d, want %q/7", got.SessionID, got.ProcessedBits, s.SessionID)
	}
}

func TestCreateWithoutBits(t *testing.T) {
	resetSessions(t)
	s := createSession(t, newRouter(), `{}`)
	if s.ProcessedBits != 0 {
		t.Fatalf("processedBits = %d, want 0", s.ProcessedBits)
	}
}

func TestUnknownSession404(t *testing.T) {
	resetSessions(t)
	h := newRouter()
	if rec := do(h, "GET", "/api/sessions/nope", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get status %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/sessions/nope/process", `{"bits":"1"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("process status %d", rec.Code)
	}
}

func TestMalformedJSON400(t *testing.T) {
	resetSessions(t)
	h := newRouter()
	if rec := do(h, "POST", "/api/sessions", `{bad`); rec.Code != http.StatusBadRequest {
		t.Fatalf("create status %d", rec.Code)
	}
	s := createSession(t, h, `{}`)
	if rec := do(h, "POST", "/api/sessions/"+s.SessionID+"/process", `{bad`); rec.Code != http.StatusBadRequest {
		t.Fatalf("process status %d", rec.Code)
	}
}

func TestOverLimitBody413(t *testing.T) {
	resetSessions(t)
	h := newRouter()
	big := `{"bits":"` + strings.Repeat("1", maxBodyBytes) + `"}`
	bigCreate := `{"initial_bits":"` + strings.Repeat("1", maxBodyBytes) + `"}`

	if rec := do(h, "POST", "/api/sessions", bigCreate); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("create status %d, want 413", rec.Code)
	}
	if n := len(sessions); n != 0 {
		t.Fatalf("%d sessions left after rejected create", n)
	}
	s := createSession(t, h, `{}`)
	if rec := do(h, "POST", "/api/sessions/"+s.SessionID+"/process", big); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("process status %d, want 413", rec.Code)
	}
}

func TestConcurrentSameSession(t *testing.T) {
	resetSessions(t)
	h := newRouter()
	s := createSession(t, h, `{"initial_bits":"1"}`)

	const workers, iters = 8, 25
	var wg sync.WaitGroup
	errs := make(chan string, workers*iters*2)
	for i := 0; i < workers; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				rec := do(h, "POST", "/api/sessions/"+s.SessionID+"/process", `{"bits":"10"}`)
				if rec.Code != http.StatusOK {
					errs <- "process status " + http.StatusText(rec.Code)
				}
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				rec := do(h, "GET", "/api/sessions/"+s.SessionID, "")
				if rec.Code != http.StatusOK {
					errs <- "get status " + http.StatusText(rec.Code)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}

	rec := do(h, "GET", "/api/sessions/"+s.SessionID, "")
	if got, want := decode(t, rec).ProcessedBits, uint64(1+workers*iters*2); got != want {
		t.Fatalf("processedBits = %d, want %d", got, want)
	}
}

func TestNewServerTimeouts(t *testing.T) {
	srv := newServer(":0", newRouter())
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("timeouts must be non-zero: %+v", srv)
	}
}
