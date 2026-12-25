package session

import (
	"errors"
	"sync"
	"time"
)

// ErrUpgradeInProgress is returned when a new WebRTC offer arrives while the
// server is waiting for active calls to end before an upgrade.
var ErrUpgradeInProgress = errors.New("server is upgrading; retry shortly")

// upgradeGate blocks HTTP requests on a freshly started upgrade child process
// until the old process has handed over its WebSocket and collaboration state.
type upgradeGate struct {
	mu     sync.Mutex
	ch     chan struct{}
	closed bool // true while requests are gated
}

// UpgradeGate is open (all requests pass) unless Close is called.
var UpgradeGate = newUpgradeGate()

func newUpgradeGate() *upgradeGate {
	g := &upgradeGate{ch: make(chan struct{})}
	close(g.ch)
	return g
}

// Close gates new requests until Open is called.
func (g *upgradeGate) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.closed {
		g.ch = make(chan struct{})
		g.closed = true
	}
}

// Open releases all requests waiting on the gate.
func (g *upgradeGate) Open() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		close(g.ch)
		g.closed = false
	}
}

// IsClosed reports whether the gate is currently holding requests.
func (g *upgradeGate) IsClosed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.closed
}

// Wait blocks until the gate is open or the timeout elapses.
// It returns false on timeout.
func (g *upgradeGate) Wait(timeout time.Duration) bool {
	g.mu.Lock()
	if !g.closed {
		g.mu.Unlock()
		return true
	}
	ch := g.ch
	g.mu.Unlock()

	if timeout <= 0 {
		<-ch
		return true
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		return false
	}
}
