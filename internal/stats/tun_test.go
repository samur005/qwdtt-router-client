package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeStats(t *testing.T, root, iface string, rx, tx, rp, tp int64) {
	t.Helper()
	dir := filepath.Join(root, "class", "net", iface, "statistics")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	must := func(name string, v int64) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(itoa(v)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("rx_bytes", rx)
	must("tx_bytes", tx)
	must("rx_packets", rp)
	must("tx_packets", tp)
}

func itoa(v int64) string {
	return strconvItoa(v)
}

func strconvItoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var neg bool
	if v < 0 {
		neg, v = true, -v
	}
	var b [32]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestReadSysStatsAndRate(t *testing.T) {
	root := t.TempDir()
	writeStats(t, root, "qwdtt0", 1000, 200, 10, 5)
	c := NewCollector("qwdtt0")
	c.SetSysRoot(root, "qwdtt0")
	t0 := time.Unix(1000, 0).UTC()
	c.Sample(t0)
	writeStats(t, root, "qwdtt0", 1000+12000, 200+3000, 20, 8)
	t1 := t0.Add(time.Second)
	r := c.Report(t1)
	if !r.TunUp || r.BytesIn != 13000 || r.BytesOut != 3200 {
		t.Fatalf("%+v", r)
	}
	if r.RXBps != 12000 || r.TXBps != 3000 {
		t.Fatalf("rates %+v", r)
	}
	if r.PacketsIn != 20 || r.PacketsOut != 8 {
		t.Fatalf("pkts %+v", r)
	}
}

func TestMissingTUNIsHonest(t *testing.T) {
	c := NewCollector("qwdtt0")
	c.SetSysRoot(t.TempDir(), "qwdtt0")
	r := c.Report(time.Now())
	if r.TunUp {
		t.Fatal("tun must be down")
	}
	if r.BytesIn != 0 || r.BytesOut != 0 {
		t.Fatalf("%+v", r)
	}
}
