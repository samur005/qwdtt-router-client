package connection

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/core"
	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
	"github.com/samur005/qwdtt-router-client/internal/profiles"
	"github.com/samur005/qwdtt-router-client/internal/stats"
)

type State string

const (
	StateStopped       State = "STOPPED"
	StateStarting      State = "STARTING"
	StateConnected     State = "CONNECTED"
	StateDegraded      State = "DEGRADED"
	StateReconnecting  State = "RECONNECTING"
	StateStopping      State = "STOPPING"
	StateError         State = "ERROR"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

type Snapshot struct {
	State          State      `json:"state"`
	StateChangedAt time.Time  `json:"stateChangedAt"`
	Message        string     `json:"message"`
	ProfileID      string     `json:"profileId,omitempty"`
	ProfileName    string     `json:"profileName,omitempty"`
	ServerHost     string     `json:"serverHost,omitempty"`
	Mode           string     `json:"mode,omitempty"`
	Tun            TunInfo    `json:"tun"`
	Network        NetInfo    `json:"network"`
	Autostart      bool       `json:"autostart"`
	KillSwitch     bool       `json:"killSwitch"`
	LastReconnectAt *time.Time `json:"lastReconnectAt"`
	ReconnectCount int64      `json:"reconnectCount"`
	Error          *Error `json:"error"`
}

type TunInfo struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	MTU     int    `json:"mtu,omitempty"`
	Up      bool   `json:"up"`
}

type NetInfo struct {
	Table  int      `json:"table,omitempty"`
	Fwmark string   `json:"fwmark,omitempty"`
	WAN    string   `json:"wan,omitempty"`
	LAN    []string `json:"lan,omitempty"`
}

type ConnectRequest struct {
	Profile    profiles.Profile
	Mode       string
	TunName    string
	LAN        string
	WAN        string
	LANList    []string
	AutoReconnect bool
	Listen     string
	DeviceID   string
}

type NetBackend interface {
	EnsureApply(ctx context.Context, p keenetic.Policy) (keenetic.Slot, error)
	Rollback(ctx context.Context) error
}

type Options struct {
	Tunnel        core.Tunnel
	Net           NetBackend
	Stats         *stats.Counters
	Log           func(string)
	BackoffMin    time.Duration
	BackoffMax    time.Duration
	Clock         func() time.Time
	Sleep         func(context.Context, time.Duration) error
}

type Manager struct {
	opts Options

	mu        sync.Mutex
	cond      *sync.Cond
	state     State
	changed   time.Time
	snap      Snapshot
	cancel    context.CancelFunc
	runCancel context.CancelFunc
	generation int
	slot      keenetic.Slot
}

func New(opts Options) *Manager {
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Sleep == nil {
		opts.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	if opts.BackoffMin <= 0 {
		opts.BackoffMin = time.Second
	}
	if opts.BackoffMax <= 0 {
		opts.BackoffMax = 60 * time.Second
	}
	if opts.Log == nil {
		opts.Log = func(string) {}
	}
	if opts.Stats == nil {
		opts.Stats = &stats.Counters{}
	}
	m := &Manager{opts: opts, state: StateStopped, changed: opts.Clock().UTC()}
	m.cond = sync.NewCond(&m.mu)
	m.snap = Snapshot{State: StateStopped, StateChangedAt: m.changed}
	return m
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.snap
	s.ReconnectCount = m.opts.Stats.Reconnects.Load()
	return s
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *Manager) setLocked(st State, msg string, err *Error) {
	m.state = st
	m.changed = m.opts.Clock().UTC()
	m.snap.State = st
	m.snap.StateChangedAt = m.changed
	m.snap.Message = profiles.MaskText(msg)
	m.snap.Error = err
	if err != nil {
		m.snap.Error = &Error{Code: err.Code, Message: profiles.MaskText(err.Message)}
	}
	m.cond.Broadcast()
}

var allowed = map[State]map[State]bool{
	StateStopped:      {StateStarting: true},
	StateStarting:     {StateConnected: true, StateError: true, StateStopping: true, StateReconnecting: true},
	StateConnected:    {StateDegraded: true, StateReconnecting: true, StateStopping: true, StateError: true},
	StateDegraded:     {StateConnected: true, StateReconnecting: true, StateStopping: true, StateError: true},
	StateReconnecting: {StateStarting: true, StateConnected: true, StateStopping: true, StateError: true, StateReconnecting: true},
	StateStopping:     {StateStopped: true, StateError: true},
	StateError:        {StateStarting: true, StateStopping: true, StateStopped: true},
}

func (m *Manager) transition(st State, msg string, err *Error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.transitionLocked(st, msg, err)
}

func (m *Manager) transitionLocked(st State, msg string, err *Error) error {
	if m.state == st && st != StateReconnecting {
		m.setLocked(st, msg, err)
		return nil
	}
	if !allowed[m.state][st] {
		return &Error{Code: "state_conflict", Message: fmt.Sprintf("cannot move from %s to %s", m.state, st)}
	}
	m.setLocked(st, msg, err)
	return nil
}

func (m *Manager) Connect(parent context.Context, req ConnectRequest) error {
	m.mu.Lock()
	if m.state == StateStarting || m.state == StateStopping {
		st := m.state
		m.mu.Unlock()
		return &Error{Code: "state_conflict", Message: "command incompatible with state " + string(st)}
	}
	if m.state == StateConnected || m.state == StateDegraded || m.state == StateReconnecting {
		m.mu.Unlock()
		return &Error{Code: "state_conflict", Message: "already connecting or connected; disconnect first"}
	}
	if err := m.transitionLocked(StateStarting, "starting", nil); err != nil {
		m.mu.Unlock()
		return err
	}
	m.applyRequestLocked(req)
	ctx, cancel := context.WithCancel(context.Background())
	m.runCancel = cancel
	gen := m.generation + 1
	m.generation = gen
	m.mu.Unlock()

	go m.loop(ctx, gen, req)
	return nil
}

func (m *Manager) applyRequestLocked(req ConnectRequest) {
	m.snap.ProfileID = req.Profile.ID
	m.snap.ProfileName = req.Profile.Name
	m.snap.ServerHost = req.Profile.Host
	mode := req.Mode
	if mode == "" {
		mode = req.Profile.Mode
	}
	if mode == "" {
		mode = "raw"
	}
	m.snap.Mode = mode
	m.snap.Tun.Name = req.TunName
	if m.snap.Tun.Name == "" {
		m.snap.Tun.Name = "qwdtt0"
	}
	m.snap.Network.WAN = req.WAN
	m.snap.Network.LAN = req.LANList
	if len(m.snap.Network.LAN) == 0 && req.LAN != "" {
		m.snap.Network.LAN = []string{req.LAN}
	}
	m.snap.Autostart = req.AutoReconnect
}

func (m *Manager) loop(ctx context.Context, gen int, req ConnectRequest) {
	backoff := m.opts.BackoffMin
	first := true
	for {
		if ctx.Err() != nil {
			m.finishStop()
			return
		}
		m.mu.Lock()
		if m.generation != gen {
			m.mu.Unlock()
			return
		}
		st := m.state
		m.mu.Unlock()
		if st == StateStopping {
			m.finishStop()
			return
		}
		if !first {
			m.opts.Stats.AddReconnect()
			now := m.opts.Clock().UTC()
			m.mu.Lock()
			m.snap.LastReconnectAt = &now
			_ = m.transitionLocked(StateReconnecting, "reconnecting", nil)
			m.mu.Unlock()
			if err := m.opts.Sleep(ctx, backoff); err != nil {
				m.finishStop()
				return
			}
			backoff *= 2
			if backoff > m.opts.BackoffMax {
				backoff = m.opts.BackoffMax
			}
			m.mu.Lock()
			if m.state == StateStopping || m.generation != gen {
				m.mu.Unlock()
				m.finishStop()
				return
			}
			_ = m.transitionLocked(StateStarting, "starting", nil)
			m.mu.Unlock()
		}
		first = false

		err := m.session(ctx, req)
		if ctx.Err() != nil {
			m.finishStop()
			return
		}
		if err == nil {
			// session ended cleanly (tunnel returned nil) — treat as lost if still running
			err = fmt.Errorf("datapath exited")
		}
		if !req.AutoReconnect {
			_ = m.transition(StateError, err.Error(), &Error{Code: classify(err), Message: err.Error()})
			m.cleanupNet()
			return
		}
		m.opts.Log("session ended: " + profiles.MaskText(err.Error()) + "; will reconnect")
		_ = m.transition(StateReconnecting, err.Error(), &Error{Code: classify(err), Message: err.Error()})
		m.cleanupNet()
	}
}

func classify(err error) string {
	if err == nil {
		return "internal_error"
	}
	s := err.Error()
	if containsAny(s, "DENIED", "FATAL_AUTH", "wrong_password", "expired", "device_mismatch") {
		return "protocol_rejected"
	}
	if containsAny(s, "slot_conflict", "resource_busy") {
		return "resource_busy"
	}
	return "internal_error"
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		if len(p) > 0 && len(s) >= len(p) {
			for i := 0; i+len(p) <= len(s); i++ {
				if s[i:i+len(p)] == p {
					return true
				}
			}
		}
	}
	return false
}

func (m *Manager) session(ctx context.Context, req ConnectRequest) error {
	if m.opts.Net != nil {
		lan := req.LAN
		if lan == "" && len(req.LANList) > 0 {
			lan = req.LANList[0]
		}
		tun := req.TunName
		if tun == "" {
			tun = "qwdtt0"
		}
		slot, err := m.opts.Net.EnsureApply(ctx, keenetic.Policy{
			TUN:           tun,
			LANIfaces:     req.LANList,
			WANIfaces:     []string{req.WAN},
			EndpointHosts: []string{req.Profile.Peer()},
		})
		if err != nil {
			return err
		}
		m.mu.Lock()
		m.slot = slot
		m.snap.Network.Table = slot.Table
		m.snap.Network.Fwmark = slot.MarkHex()
		m.mu.Unlock()
	}

	if m.opts.Tunnel == nil {
		m.cleanupNet()
		return fmt.Errorf("no tunnel implementation configured")
	}

	cfg := core.Config{
		Peer:         req.Profile.Peer(),
		Password:     req.Profile.Password,
		DeviceID:     req.DeviceID,
		Hashes:       req.Profile.Hashes,
		Workers:      req.Profile.Workers,
		Mode:         req.Mode,
		Listen:       req.Listen,
		TunName:      req.TunName,
		LANInterface: req.LAN,
		OnStatus: func(st core.Status) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if st.TunName != "" {
				m.snap.Tun.Name = st.TunName
			}
			if st.Address != "" {
				m.snap.Tun.Address = st.Address
			}
			if st.MTU != 0 {
				m.snap.Tun.MTU = st.MTU
			}
			if st.Kind == "rawconf" || st.Kind == "wgconf" {
				m.snap.Tun.Up = true
				m.opts.Stats.MarkConnected()
				_ = m.transitionLocked(StateConnected, "connected", nil)
			}
			if st.Kind == "error" && m.state == StateConnected {
				_ = m.transitionLocked(StateDegraded, st.Message, &Error{Code: "internal_error", Message: st.Message})
			}
			if st.Message != "" && st.Kind != "error" {
				m.snap.Message = st.Message
			}
		},
	}
	if cfg.Mode == "" {
		cfg.Mode = req.Profile.Mode
	}
	if cfg.TunName == "" {
		cfg.TunName = "qwdtt0"
	}

	err := m.opts.Tunnel.Start(ctx, cfg)
	return err
}

func (m *Manager) cleanupNet() {
	if m.opts.Net == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := m.opts.Net.Rollback(ctx); err != nil {
		m.opts.Log("rollback: " + err.Error())
	}
	m.mu.Lock()
	m.snap.Tun.Up = false
	m.mu.Unlock()
}

func (m *Manager) Disconnect() error {
	m.mu.Lock()
	switch m.state {
	case StateStopped:
		m.mu.Unlock()
		return nil
	case StateStopping:
		m.mu.Unlock()
		return nil
	}
	if err := m.transitionLocked(StateStopping, "stopping", nil); err != nil {
		m.mu.Unlock()
		return err
	}
	cancel := m.runCancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	// Wait until STOPPED or ERROR (rollback happens in loop/finishStop).
	deadline := time.After(15 * time.Second)
	for {
		m.mu.Lock()
		st := m.state
		m.mu.Unlock()
		if st == StateStopped || st == StateError {
			return nil
		}
		select {
		case <-deadline:
			m.cleanupNet()
			_ = m.transition(StateStopped, "stop timed out, rules rolled back", nil)
			return nil
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (m *Manager) finishStop() {
	m.cleanupNet()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state == StateStopping || m.state == StateStarting || m.state == StateReconnecting || m.state == StateConnected || m.state == StateDegraded {
		m.setLocked(StateStopped, "stopped", nil)
	}
	m.snap.Tun.Up = false
}

// MarkDegraded is used by health probes / tests.
func (m *Manager) MarkDegraded(msg string) error {
	return m.transition(StateDegraded, msg, &Error{Code: "internal_error", Message: msg})
}

func (m *Manager) MarkConnected() error {
	return m.transition(StateConnected, "connected", nil)
}
