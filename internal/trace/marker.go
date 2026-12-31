//go:build linux && (arm64 || amd64)

package trace

import (
	"encoding/json"
	"fmt"
	"net"
	"sync/atomic"
	"time"
)

type markRequest struct {
	Request
	at    time.Time
	reply chan Reply
}

// marker takes requests to end a record and remembers how far the current one is.
type marker struct {
	requests chan *markRequest
	pending  atomic.Int32 // requests that have not been answered
	queue    []*markRequest
	since    time.Time // start of the current record
	hitAt    time.Time // last time a function was entered for the first time
	stopping bool
	stopAt   time.Time
}

func (m *marker) lastHit() { m.hitAt = time.Now() }

// listen serves "reach mark" on a unix socket.
func (m *marker) listen(sock string, ring func()) (func(), error) {
	l, err := net.Listen("unix", sock)
	if err != nil {
		return nil, fmt.Errorf("listen for marks: %w", err)
	}
	m.requests = make(chan *markRequest, 64)
	quit := make(chan struct{})
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go m.serve(c, ring, quit)
		}
	}()
	return func() { close(quit); l.Close() }, nil
}

// take moves what arrived into the queue. Only the loop calls it.
func (m *marker) take() {
	for {
		select {
		case r := <-m.requests:
			m.queue = append(m.queue, r)
		default:
			return
		}
	}
}

func (m *marker) serve(c net.Conn, ring func(), quit <-chan struct{}) {
	defer c.Close()
	req := &markRequest{reply: make(chan Reply, 1), at: time.Now()}
	if err := json.NewDecoder(c).Decode(&req.Request); err != nil {
		json.NewEncoder(c).Encode(Reply{Error: "bad request: " + err.Error()})
		return
	}
	m.pending.Add(1)
	defer m.pending.Add(-1)
	select {
	case m.requests <- req:
		ring()
	case <-quit:
		return
	}
	select {
	case r := <-req.reply:
		json.NewEncoder(c).Encode(r)
	case <-quit:
	}
}

func (m *marker) fail(why string) {
	for _, r := range m.queue {
		r.reply <- Reply{Error: why}
	}
	m.queue = nil
}

// due reports whether the first request has waited long enough for quiet.
func (m *marker) due() bool {
	if len(m.queue) == 0 {
		return false
	}
	r := m.queue[0]
	quietSince := r.at
	if m.hitAt.After(quietSince) {
		quietSince = m.hitAt
	}
	return r.Wait == 0 || time.Since(quietSince) >= 300*time.Millisecond || time.Since(r.at) >= r.Wait
}
