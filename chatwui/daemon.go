package chatwui

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// DaemonState is what GET /daemon answers: whether the server made sure
// clientd runs (goframework R114, chatclient.EnsureDaemon), and why not.
type DaemonState struct {
	// State is "running", "starting" (being started), "failed" (Error
	// says why, in the daemon's own words) or "" (not this server's to
	// start: Config.Ensure is nil).
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

// retryAfter is how long after a failure a page's asking tries again.
const retryAfter = 5 * time.Second

// daemon starts clientd when it is not running: once when the server is
// made, and again when a page asks after a failure, retryAfter apart.
type daemon struct {
	ensure func(ctx context.Context, starting func()) error

	mu      sync.Mutex
	state   DaemonState
	running bool
	tried   time.Time
}

// attempt starts one try in the background, unless one is under way.
func (thisRef *daemon) attempt() {
	thisRef.mu.Lock()
	if thisRef.running {
		thisRef.mu.Unlock()
		return
	}
	thisRef.running, thisRef.tried = true, time.Now()
	thisRef.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		err := thisRef.ensure(ctx, func() {
			thisRef.mu.Lock()
			thisRef.state = DaemonState{State: "starting"}
			thisRef.mu.Unlock()
		})
		thisRef.mu.Lock()
		defer thisRef.mu.Unlock()
		thisRef.running = false
		if err != nil {
			thisRef.state = DaemonState{State: "failed", Error: err.Error()}
		} else {
			thisRef.state = DaemonState{State: "running"}
		}
	}()
}

// now is the state; asked after a failure, it tries again.
func (thisRef *daemon) now() DaemonState {
	thisRef.mu.Lock()
	state, again := thisRef.state, thisRef.state.State == "failed" && !thisRef.running && time.Since(thisRef.tried) >= retryAfter
	thisRef.mu.Unlock()
	if again {
		thisRef.attempt()
	}
	return state
}

func (thisRef *daemon) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	var state DaemonState
	if thisRef.ensure != nil {
		state = thisRef.now()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(state)
}
