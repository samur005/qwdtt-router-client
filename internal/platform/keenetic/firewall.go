package keenetic

import (
	"context"
	"fmt"
	"net"
	"strings"
)

// Policy describes resources this client is allowed to create.
type Policy struct {
	Slot          Slot
	TUN           string
	WANIfaces     []string
	LANIfaces     []string
	EndpointHosts []string // TURN/WG/RAW endpoints that must bypass the tunnel
	DNSServers    []string
	MTU           int
	TUNAddr       string // e.g. 10.7.0.2/32
}

type applied struct {
	iptables [][]string
	ip       [][]string
	ipset    [][]string
}

// Backend applies and rolls back only QWDTT_* rules.
type Backend struct {
	Runner    Runner
	log       func(string)
	last      applied
	StateFile string
}

func NewBackend(r Runner) *Backend {
	return &Backend{Runner: r, log: func(string) {}}
}

func (b *Backend) SetLogger(fn func(string)) { b.log = fn }

func (b *Backend) run(ctx context.Context, name string, args ...string) error {
	if name == "iptables" {
		for _, a := range args {
			if a == "-F" && !containsPrefix(args, "QWDTT_") && !hasChainArg(args) {
				return fmt.Errorf("refusing global iptables -F")
			}
		}
	}
	if name == "ip" && len(args) >= 2 && args[0] == "route" {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "default") && (strings.Contains(joined, "table main") || !strings.Contains(joined, "table ")) {
			return fmt.Errorf("refusing to change the main default route")
		}
	}
	_, stderr, err := b.Runner.Run(ctx, name, args...)
	if err != nil {
		return fmt.Errorf("%s %s: %v %s", name, strings.Join(args, " "), err, stderr)
	}
	switch name {
	case "iptables":
		b.last.iptables = append(b.last.iptables, append([]string{}, args...))
	case "ip":
		b.last.ip = append(b.last.ip, append([]string{}, args...))
	case "ipset":
		b.last.ipset = append(b.last.ipset, append([]string{}, args...))
	}
	return nil
}

func hasChainArg(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, ChainPrefix) {
			return true
		}
	}
	return false
}

func containsPrefix(args []string, p string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, p) {
			return true
		}
	}
	return false
}

func (b *Backend) Apply(ctx context.Context, p Policy) error {
	if err := RejectIfForbiddenRequested(p.Slot.Table, p.Slot.Mark); err != nil {
		return err
	}
	if p.TUN == "" {
		p.TUN = TUNName
	}
	// Create owned chains only.
	chains := []string{"QWDTT_MARK", "QWDTT_BYPASS", "QWDTT_LAN"}
	for _, c := range chains {
		_ = b.run(ctx, "iptables", "-t", "mangle", "-N", c) // exists is ok; ignore via best-effort
		// flush only our chain
		if err := b.run(ctx, "iptables", "-t", "mangle", "-F", c); err != nil {
			// if -N failed because it exists, -F should work; if both fail, rollback
			b.Rollback(ctx)
			return err
		}
	}

	mark := p.Slot.MarkHex()
	table := fmt.Sprintf("%d", p.Slot.Table)

	// Endpoint bypass (WAN / unmarked): prevent TURN recursion.
	for _, ep := range p.EndpointHosts {
		ip := ep
		if host, _, err := net.SplitHostPort(ep); err == nil {
			ip = host
		}
		if net.ParseIP(ip) == nil {
			continue // domains need ipset after DNS; skipped at this stage if unresolved
		}
		if err := b.run(ctx, "iptables", "-t", "mangle", "-A", "QWDTT_BYPASS", "-d", ip, "-j", "RETURN"); err != nil {
			b.Rollback(ctx)
			return err
		}
		if err := b.run(ctx, "ip", "rule", "add", "to", ip, "lookup", "main", "pref", "25090"); err != nil {
			b.Rollback(ctx)
			return err
		}
	}

	if p.TUNAddr != "" {
		if err := b.run(ctx, "ip", "addr", "replace", p.TUNAddr, "dev", p.TUN); err != nil {
			b.Rollback(ctx)
			return err
		}
	}
	if err := b.run(ctx, "ip", "link", "set", "dev", p.TUN, "up"); err != nil {
		b.Rollback(ctx)
		return err
	}
	if p.MTU > 0 {
		_ = b.run(ctx, "ip", "link", "set", "dev", p.TUN, "mtu", fmt.Sprintf("%d", p.MTU))
	}

	// Policy routing: marked packets via our table, default via TUN — never via main.
	if err := b.run(ctx, "ip", "route", "replace", "default", "dev", p.TUN, "table", table); err != nil {
		b.Rollback(ctx)
		return err
	}
	if err := b.run(ctx, "ip", "rule", "add", "fwmark", mark, "lookup", table, "pref", "25100"); err != nil {
		b.Rollback(ctx)
		return err
	}

	// Hook our chain from PREROUTING — we add a jump to QWDTT_MARK, we do not flush PREROUTING.
	if err := b.run(ctx, "iptables", "-t", "mangle", "-C", "PREROUTING", "-j", "QWDTT_MARK"); err != nil {
		if err := b.run(ctx, "iptables", "-t", "mangle", "-A", "PREROUTING", "-j", "QWDTT_MARK"); err != nil {
			b.Rollback(ctx)
			return err
		}
	}
	if err := b.run(ctx, "iptables", "-t", "mangle", "-A", "QWDTT_MARK", "-j", "QWDTT_BYPASS"); err != nil {
		b.Rollback(ctx)
		return err
	}
	return nil
}

// Rollback removes only QWDTT_* chains, our ip rules (pref 25090/25100 and fwmark/table slot),
// and our table default. It never runs iptables -F without a QWDTT_* chain and never
// touches the main default route.
func (b *Backend) Rollback(ctx context.Context) error {
	var errs []string
	// Best-effort delete of jumps and chains.
	b.RollbackDNS(ctx)
	RollbackIPSets(ctx, b.Runner)
	for _, hook := range []string{"PREROUTING", "FORWARD", "OUTPUT"} {
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "mangle", "-D", hook, "-j", "QWDTT_MARK")
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "filter", "-D", hook, "-j", "QWDTT_LAN")
	}
	for _, c := range []string{"QWDTT_MARK", "QWDTT_BYPASS", "QWDTT_LAN", "QWDTT_PRE", "QWDTT_DNS", "QWDTT_SRC_VPN"} {
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "mangle", "-F", c)
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "mangle", "-X", c)
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "filter", "-F", c)
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "filter", "-X", c)
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "nat", "-F", c)
		_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "nat", "-X", c)
	}
	// delete rules that mention our marks/tables from last apply, plus known prefs
	for _, pref := range []string{"25090", "25100"} {
		// may need several deletes
		for i := 0; i < 16; i++ {
			_, _, err := b.Runner.Run(ctx, "ip", "rule", "del", "pref", pref)
			if err != nil {
				break
			}
		}
	}
	if b.last.SlotValid() {
		_, _, _ = b.Runner.Run(ctx, "ip", "route", "flush", "table", fmt.Sprintf("%d", b.lastTable()))
	}
	b.last = applied{}
	if b.StateFile != "" {
		_ = MarkStateInactive(b.StateFile)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (a applied) SlotValid() bool { return len(a.ip) > 0 }

func (b *Backend) lastTable() int {
	for _, args := range b.last.ip {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "table ") {
			fields := strings.Fields(joined)
			for i, f := range fields {
				if f == "table" && i+1 < len(fields) {
					var t int
					fmt.Sscanf(fields[i+1], "%d", &t)
					if t != 0 {
						return t
					}
				}
			}
		}
	}
	return PreferredTable
}

// EnsureApply is the high-level entry: detect occupancy, allocate slot, apply, rollback on error.
func (b *Backend) EnsureApply(ctx context.Context, p Policy) (Slot, error) {
	if p.Slot.Table != 0 || p.Slot.Mark != 0 {
		if err := RejectIfForbiddenRequested(p.Slot.Table, p.Slot.Mark); err != nil {
			return Slot{}, err
		}
	}
	occ, err := DetectOccupancy(ctx, b.Runner)
	if err != nil {
		return Slot{}, err
	}
	if p.Slot.Table == 0 || p.Slot.Mark == 0 {
		slot, err := AllocateSlot(occ)
		if err != nil {
			return Slot{}, err
		}
		p.Slot = slot
	} else {
		if _, used := occ.Tables[p.Slot.Table]; used {
			return Slot{}, fmt.Errorf("slot_conflict: table %d already occupied", p.Slot.Table)
		}
		if _, used := occ.Marks[p.Slot.Mark]; used {
			return Slot{}, fmt.Errorf("slot_conflict: fwmark 0x%x already occupied", p.Slot.Mark)
		}
	}
	if err := b.Apply(ctx, p); err != nil {
		return Slot{}, err
	}
	if b.StateFile != "" {
		_ = b.SaveState(b.StateFile, NetworkState{
			Table: p.Slot.Table, Mark: p.Slot.Mark, Fwmark: p.Slot.MarkHex(),
			TUN: p.TUN, TUNAddr: p.TUNAddr, MTU: p.MTU,
			Endpoints: p.EndpointHosts, Active: true,
		})
	}
	return p.Slot, nil
}
