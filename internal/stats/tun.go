package stats

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TunCounters is a point-in-time reading of a Linux netdev statistics directory.
type TunCounters struct {
	Name      string
	RXBytes   int64
	TXBytes   int64
	RXPackets int64
	TXPackets int64
	Up        bool
	At        time.Time
}

// ReadSysStats reads /sys/class/net/<iface>/statistics/{rx,tx}_{bytes,packets}.
// sysRoot is typically "/sys"; tests pass a fake tree.
func ReadSysStats(sysRoot, iface string, now time.Time) (TunCounters, error) {
	c := TunCounters{Name: iface, At: now}
	base := filepath.Join(sysRoot, "class", "net", iface, "statistics")
	var err error
	if c.RXBytes, err = readIntFile(filepath.Join(base, "rx_bytes")); err != nil {
		return c, err
	}
	if c.TXBytes, err = readIntFile(filepath.Join(base, "tx_bytes")); err != nil {
		return c, err
	}
	c.RXPackets, _ = readIntFile(filepath.Join(base, "rx_packets"))
	c.TXPackets, _ = readIntFile(filepath.Join(base, "tx_packets"))
	c.Up = true
	return c, nil
}

func readIntFile(path string) (int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(string(b))
	return strconv.ParseInt(s, 10, 64)
}

// Collector samples TUN sysfs and datapath counters and computes rates.
// 64-bit atomics stay on Counters (first fields) for 32-bit alignment.
type Collector struct {
	*Counters
	sysRoot      string
	iface        string
	processStart time.Time

	mu       sync.Mutex
	prev     TunCounters
	rxBps    int64
	txBps    int64
	tunUp    bool
	lastTun  TunCounters
	lastErr  string
}

func NewCollector(iface string) *Collector {
	if iface == "" {
		iface = "qwdtt0"
	}
	c := &Collector{
		Counters:     &Counters{},
		sysRoot:      "/sys",
		iface:        iface,
		processStart: time.Now().UTC(),
	}
	c.MarkStarted()
	return c
}

func (c *Collector) SetSysRoot(root, iface string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if root != "" {
		c.sysRoot = root
	}
	if iface != "" {
		c.iface = iface
	}
}

func (c *Collector) ProcessStart() time.Time { return c.processStart }

func (c *Collector) SetLastError(msg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastErr = msg
}

func (c *Collector) LastError() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

// Sample reads sysfs and updates rates. Missing TUN is not an error: tunUp=false, bytes stay at last latch or 0.
func (c *Collector) Sample(now time.Time) TunCounters {
	c.mu.Lock()
	root, iface := c.sysRoot, c.iface
	c.mu.Unlock()
	got, err := ReadSysStats(root, iface, now)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.tunUp = false
		return TunCounters{Name: iface, At: now, Up: false}
	}
	if c.prev.At.IsZero() {
		c.prev = got
		c.lastTun = got
		c.tunUp = true
		c.Counters.BytesIn.Store(got.RXBytes)
		c.Counters.BytesOut.Store(got.TXBytes)
		c.Counters.PacketsIn.Store(got.RXPackets)
		c.Counters.PacketsOut.Store(got.TXPackets)
		return got
	}
	dt := got.At.Sub(c.prev.At).Seconds()
	if dt > 0 {
		c.rxBps = int64(float64(got.RXBytes-c.prev.RXBytes) / dt)
		c.txBps = int64(float64(got.TXBytes-c.prev.TXBytes) / dt)
		if c.rxBps < 0 {
			c.rxBps = 0
		}
		if c.txBps < 0 {
			c.txBps = 0
		}
	}
	c.prev = got
	c.lastTun = got
	c.tunUp = true
	c.Counters.BytesIn.Store(got.RXBytes)
	c.Counters.BytesOut.Store(got.TXBytes)
	c.Counters.PacketsIn.Store(got.RXPackets)
	c.Counters.PacketsOut.Store(got.TXPackets)
	return got
}

type Report struct {
	Snapshot
	RXBps               int64     `json:"rxBps"`
	TXBps               int64     `json:"txBps"`
	TunUp               bool      `json:"tunUp"`
	TunName             string    `json:"tunName"`
	ProcessUptimeSeconds int64    `json:"processUptimeSeconds"`
	LastError           string    `json:"lastError,omitempty"`
	SampledAt           time.Time `json:"sampledAt,omitempty"`
}

func (c *Collector) Report(now time.Time) Report {
	_ = c.Sample(now)
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.Counters.Snapshot()
	var proc int64
	if !c.processStart.IsZero() {
		proc = int64(now.Sub(c.processStart).Seconds())
		if proc < 0 {
			proc = 0
		}
	}
	return Report{
		Snapshot:             s,
		RXBps:                c.rxBps,
		TXBps:                c.txBps,
		TunUp:                c.tunUp,
		TunName:              c.iface,
		ProcessUptimeSeconds: proc,
		LastError:            c.lastErr,
		SampledAt:            now.UTC(),
	}
}
