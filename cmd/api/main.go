package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	session "github.com/shaoyanji/fibtransponder/internal/session" // Import new session package
)

const (
	// maxBodyBytes caps request body size for POST handlers.
	maxBodyBytes = 1 << 20 // 1 MiB

	listenAddr        = ":8080"
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 120 * time.Second // processing up to 1 MiB of bits can be slow
	idleTimeout       = 120 * time.Second
)

// lockedSession pairs a session with its own mutex. mu must be held for any
// read or write of state, including JSON encoding.
type lockedSession struct {
	mu    sync.Mutex
	state *session.SessionState
}

var (
	sessions   = make(map[string]*lockedSession)
	sessionsMu sync.RWMutex // guards the sessions map only
)

// lookupSession returns the session with the given ID, if any.
func lookupSession(id string) (*lockedSession, bool) {
	sessionsMu.RLock()
	defer sessionsMu.RUnlock()
	ls, ok := sessions[id]
	return ls, ok
}

// decodeBody decodes a JSON body into v, writing an error response and
// returning false on failure (413 if over the size limit, otherwise 400).
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return false
	}
	return true
}

// encodeSessionLocked refreshes and encodes the session while the caller holds ls.mu,
// then returns the encoded bytes so the response is written after unlock.
// Caller must hold ls.mu.
func encodeSessionLocked(ls *lockedSession) ([]byte, error) {
	// Ingest does not render display strings per bit; refresh before serializing.
	ls.state.RefreshOutputs()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(ls.state); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeJSON(w http.ResponseWriter, body []byte, err error) {
	if err != nil {
		http.Error(w, "failed to encode session", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}

// Request body for creating a session
type CreateSessionRequest struct {
	InitialBits string `json:"initial_bits"`
}

// Request body for processing bits
type ProcessBitsRequest struct {
	Bits string `json:"bits"`
}

// createSessionHandler handles POST /api/sessions
func createSessionHandler(w http.ResponseWriter, r *http.Request) {
	var req CreateSessionRequest
	if !decodeBody(w, r, &req) {
		return
	}

	sessionID := uuid.New().String()
	ls := &lockedSession{state: session.NewSession(sessionID)}

	// Process initial bits before publishing, so a failure leaves nothing behind.
	ls.mu.Lock()
	if req.InitialBits != "" {
		if err := ls.state.ProcessBits(req.InitialBits); err != nil {
			ls.mu.Unlock()
			http.Error(w, fmt.Sprintf("failed to process initial bits: %v", err), http.StatusBadRequest)
			return
		}
	}
	out, err := encodeSessionLocked(ls)
	ls.mu.Unlock()

	sessionsMu.Lock()
	sessions[sessionID] = ls
	sessionsMu.Unlock()

	writeJSON(w, out, err)
}

// processBitsHandler handles POST /api/sessions/{session_id}/process
func processBitsHandler(w http.ResponseWriter, r *http.Request) {
	ls, found := lookupSession(mux.Vars(r)["session_id"])
	if !found {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	var req ProcessBitsRequest
	if !decodeBody(w, r, &req) {
		return
	}

	ls.mu.Lock()
	if err := ls.state.ProcessBits(req.Bits); err != nil {
		ls.mu.Unlock()
		http.Error(w, fmt.Sprintf("failed to process bits: %v", err), http.StatusBadRequest)
		return
	}
	out, err := encodeSessionLocked(ls)
	ls.mu.Unlock()

	writeJSON(w, out, err)
}

// getSessionHandler handles GET /api/sessions/{session_id}
func getSessionHandler(w http.ResponseWriter, r *http.Request) {
	ls, found := lookupSession(mux.Vars(r)["session_id"])
	if !found {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	ls.mu.Lock()
	out, err := encodeSessionLocked(ls)
	ls.mu.Unlock()

	writeJSON(w, out, err)
}

// newRouter builds the API router.
func newRouter() *mux.Router {
	router := mux.NewRouter()
	router.HandleFunc("/api/sessions", createSessionHandler).Methods("POST")
	router.HandleFunc("/api/sessions/{session_id}/process", processBitsHandler).Methods("POST")
	router.HandleFunc("/api/sessions/{session_id}", getSessionHandler).Methods("GET")
	return router
}

// newServer builds the HTTP server with timeouts configured.
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func main() {
	log.Println("FibTransponder API Service starting on " + listenAddr)
	log.Fatal(newServer(listenAddr, newRouter()).ListenAndServe())
}
