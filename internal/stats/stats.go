package stats

import (
	"sync"
	"sync/atomic"
	"time"
)

// Counters holds transfer and session statistics. 64-bit atomics are the first
// fields of the struct so they stay 8-byte aligned on 32-bit MIPS/ARMv7.
type Counters struct {
	BytesIn        atomic.Int64
	BytesOut       atomic.Int64
	PacketsIn      atomic.Int64
	PacketsOut     atomic.Int64
	Reconnects     atomic.Int64
	StartedAtUnix  atomic.Int64
	ConnectedUnix  atomic.Int64

	mu       sync.Mutex
	snapshot Snapshot
}

type Snapshot struct {
	BytesIn       int64     `json:"bytesIn"`
	BytesOut      int64     `json:"bytesOut"`
	PacketsIn     int64     `json:"packetsIn"`
	PacketsOut    int64     `json:"packetsOut"`
	Reconnects    int64     `json:"reconnects"`
	UptimeSeconds int64     `json:"uptimeSeconds"`
	Since         time.Time `json:"since,omitempty"`
}

func (c *Counters) MarkStarted() {
	c.StartedAtUnix.Store(time.Now().Unix())
}

func (c *Counters) MarkConnected() {
	c.ConnectedUnix.Store(time.Now().Unix())
}

func (c *Counters) AddReconnect() { c.Reconnects.Add(1) }

func (c *Counters) ResetSession() {
	c.BytesIn.Store(0)
	c.BytesOut.Store(0)
	c.PacketsIn.Store(0)
	c.PacketsOut.Store(0)
	c.ConnectedUnix.Store(0)
}

func (c *Counters) Snapshot() Snapshot {
	now := time.Now().Unix()
	start := c.ConnectedUnix.Load()
	if start == 0 {
		start = c.StartedAtUnix.Load()
	}
	var up int64
	var since time.Time
	if start > 0 {
		up = now - start
		if up < 0 {
			up = 0
		}
		since = time.Unix(start, 0).UTC()
	}
	return Snapshot{
		BytesIn:       c.BytesIn.Load(),
		BytesOut:      c.BytesOut.Load(),
		PacketsIn:     c.PacketsIn.Load(),
		PacketsOut:    c.PacketsOut.Load(),
		Reconnects:    c.Reconnects.Load(),
		UptimeSeconds: up,
		Since:         since,
	}
}
