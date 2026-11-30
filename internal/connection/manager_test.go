package connection

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/core"
	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
	"github.com/samur005/qwdtt-router-client/internal/profiles"
)

type fakeTunnel struct {
	mu      sync.Mutex
	starts  int
	hold    time.Duration
	err     error
	emit    bool
	started chan struct{}
}

func (f *fakeTunnel) Start(ctx context.Context, cfg core.Config) error {
	f.mu.Lock()
	f.starts++
	if f.started != nil {
		select {
		case <-f.started:
		default:
			close(f.started)
		}
	}
	hold := f.hold
	err := f.err
	emit := f.emit
	f.mu.Unlock()
	if emit && cfg.OnStatus != nil {
		cfg.OnStatus(core.Status{Kind: "rawconf", Address: "10.7.0.2", MTU: 1280, TunName: "qwdtt0"})
	}
	if hold > 0 {
		t := time.NewTimer(hold)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	} else {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
	}
	return err
}

type fakeNet struct {
	mu       sync.Mutex
	applies  int
	rollbacks int
	err      error
	slot     keenetic.Slot
}

func (n *fakeNet) EnsureApply(context.Context, keenetic.Policy) (keenetic.Slot, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.applies++
	if n.err != nil {
		return keenetic.Slot{}, n.err
	}
	if n.slot.Table == 0 {
		return keenetic.Slot{Table: 25180, Mark: 0x5144}, nil
	}
	return n.slot, nil
}

func (n *fakeNet) Rollback(context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.rollbacks++
	return nil
}

func testReq() ConnectRequest {
	return ConnectRequest{
		Profile: profiles.Profile{ID: "p1", Name: "Home", Host: "203.0.113.10", DTLSPort: 56000, Password: "s3cret", Hashes: []string{"h"}, Workers: 9},
		Mode:    "raw",
		TunName: "qwdtt0",
		LAN:     "br0",
		WAN:     "eth3",
	}
}

func waitState(t *testing.T, m *Manager, want State, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if m.State() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("state %s, want %s", m.State(), want)
}

func TestConnectSuccessAndDisconnect(t *testing.T) {
	tun := &fakeTunnel{hold: 5 * time.Second, emit: true, started: make(chan struct{})}
	netb := &fakeNet{}
	m := New(Options{Tunnel: tun, Net: netb})
	if m.State() != StateStopped {
		t.Fatal(m.State())
	}
	if err := m.Connect(context.Background(), testReq()); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, StateConnected, time.Second)
	snap := m.Snapshot()
	if snap.Tun.Address != "10.7.0.2" || snap.Network.Table != 25180 || snap.Network.Fwmark != "0x5144" {
		t.Fatalf("%+v", snap)
	}
	if snap.ServerHost != "203.0.113.10" || snap.ProfileName != "Home" {
		t.Fatalf("%+v", snap)
	}
	if err := m.Disconnect(); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, StateStopped, time.Second)
	netb.mu.Lock()
	rb := netb.rollbacks
	netb.mu.Unlock()
	if rb == 0 {
		t.Fatal("expected rollback on disconnect")
	}
}

func TestConnectWhileStartingConflict(t *testing.T) {
	started := make(chan struct{})
	tun := &fakeTunnel{hold: 5 * time.Second, started: started}
	m := New(Options{Tunnel: tun, Net: &fakeNet{}})
	if err := m.Connect(context.Background(), testReq()); err != nil {
		t.Fatal(err)
	}
	<-started
	err := m.Connect(context.Background(), testReq())
	if err == nil {
		t.Fatal("expected conflict")
	}
	se, ok := err.(*Error)
	if !ok || se.Code != "state_conflict" {
		t.Fatalf("%v", err)
	}
	_ = m.Disconnect()
}

func TestErrorWithoutReconnectAndRollback(t *testing.T) {
	tun := &fakeTunnel{err: errors.New("FATAL_AUTH: wrong_password"), emit: false}
	netb := &fakeNet{}
	m := New(Options{Tunnel: tun, Net: netb})
	if err := m.Connect(context.Background(), testReq()); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, StateError, time.Second)
	snap := m.Snapshot()
	if snap.Error == nil || snap.Error.Code != "protocol_rejected" {
		t.Fatalf("%+v", snap)
	}
	netb.mu.Lock()
	rb := netb.rollbacks
	netb.mu.Unlock()
	if rb == 0 {
		t.Fatal("expected rollback after error")
	}
}

func TestAutoReconnectBackoff(t *testing.T) {
	tun := &fakeTunnel{err: errors.New("peer down")}
	var sleeps []time.Duration
	var mu sync.Mutex
	m := New(Options{
		Tunnel:     tun,
		Net:        &fakeNet{},
		BackoffMin: 10 * time.Millisecond,
		BackoffMax: 40 * time.Millisecond,
		Sleep: func(ctx context.Context, d time.Duration) error {
			mu.Lock()
			sleeps = append(sleeps, d)
			mu.Unlock()
			return nil
		},
	})
	req := testReq()
	req.AutoReconnect = true
	if err := m.Connect(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sleeps)
		mu.Unlock()
		if n >= 3 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_ = m.Disconnect()
	waitState(t, m, StateStopped, time.Second)
	mu.Lock()
	got := append([]time.Duration(nil), sleeps...)
	mu.Unlock()
	if len(got) < 2 {
		t.Fatalf("sleeps %v", got)
	}
	if got[0] != 10*time.Millisecond || got[1] != 20*time.Millisecond {
		t.Fatalf("backoff %v", got)
	}
	if got[2] != 40*time.Millisecond {
		t.Fatalf("cap %v", got)
	}
	if m.Snapshot().ReconnectCount < 2 {
		t.Fatalf("reconnects %d", m.Snapshot().ReconnectCount)
	}
}

func TestNetApplyFailureRollsBack(t *testing.T) {
	netb := &fakeNet{err: errors.New("slot_conflict: table 25180 already occupied")}
	m := New(Options{Tunnel: &fakeTunnel{hold: time.Second}, Net: netb})
	if err := m.Connect(context.Background(), testReq()); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, StateError, time.Second)
	if m.Snapshot().Error == nil || m.Snapshot().Error.Code != "resource_busy" {
		t.Fatalf("%+v", m.Snapshot())
	}
}

func TestDegradedAndRecover(t *testing.T) {
	tun := &fakeTunnel{hold: 5 * time.Second, emit: true, started: make(chan struct{})}
	m := New(Options{Tunnel: tun, Net: &fakeNet{}})
	if err := m.Connect(context.Background(), testReq()); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, StateConnected, time.Second)
	if err := m.MarkDegraded("packet loss"); err != nil {
		t.Fatal(err)
	}
	if m.State() != StateDegraded {
		t.Fatal(m.State())
	}
	if err := m.MarkConnected(); err != nil {
		t.Fatal(err)
	}
	if m.State() != StateConnected {
		t.Fatal(m.State())
	}
	_ = m.Disconnect()
}

func TestIllegalTransition(t *testing.T) {
	m := New(Options{Tunnel: &fakeTunnel{}, Net: &fakeNet{}})
	if err := m.MarkDegraded("x"); err == nil {
		t.Fatal("STOPPED -> DEGRADED must fail")
	}
}
