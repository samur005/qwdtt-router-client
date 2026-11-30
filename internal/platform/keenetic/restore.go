package keenetic

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// NetworkState is the persisted slot/endpoint snapshot used by netfilter-restore.
type NetworkState struct {
	Table     int       `json:"table"`
	Mark      uint32    `json:"mark"`
	Fwmark    string    `json:"fwmark"`
	TUN       string    `json:"tun"`
	TUNAddr   string    `json:"tunAddr,omitempty"`
	MTU       int       `json:"mtu,omitempty"`
	WAN       string    `json:"wan,omitempty"`
	LAN       []string  `json:"lan,omitempty"`
	Endpoints []string  `json:"endpoints,omitempty"`
	AppliedAt time.Time `json:"appliedAt"`
	Active    bool      `json:"active"`
}

func (b *Backend) SaveState(path string, st NetworkState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	st.AppliedAt = time.Now().UTC()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func LoadState(path string) (NetworkState, error) {
	var st NetworkState
	data, err := os.ReadFile(path)
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, err
	}
	return st, nil
}

// Restore reapplies only QWDTT_* rules from a saved state (idempotent).
// If state is missing or inactive, it is a no-op (after an optional DNS cleanup).
func (b *Backend) Restore(ctx context.Context, st NetworkState) error {
	if !st.Active || st.Table == 0 {
		return nil
	}
	if err := RejectIfForbiddenRequested(st.Table, st.Mark); err != nil {
		return err
	}
	return b.Apply(ctx, Policy{
		Slot:          Slot{Table: st.Table, Mark: st.Mark},
		TUN:           st.TUN,
		TUNAddr:       st.TUNAddr,
		MTU:           st.MTU,
		WANIfaces:     []string{st.WAN},
		LANIfaces:     st.LAN,
		EndpointHosts: st.Endpoints,
	})
}

// RollbackAll removes every artifact this client is allowed to create:
// QWDTT_* filter/nat/mangle chains, our ip rules, our routing table, our ipsets.
func (b *Backend) RollbackAll(ctx context.Context) error {
	b.RollbackDNS(ctx)
	RollbackIPSets(ctx, b.Runner)
	return b.Rollback(ctx)
}

func StatePath(dataDir string) string {
	return filepath.Join(dataDir, "state", "network.json")
}

func MarkStateInactive(path string) error {
	st, err := LoadState(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	st.Active = false
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o640)
}

func FormatRestoreError(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("netfilter-restore: %v", err)
}
