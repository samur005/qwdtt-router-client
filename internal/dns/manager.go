package dns

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Store interface {
	Load(rel string, v any) error
	Save(rel string, v any, secret bool) error
	Exists(rel string) bool
}

type Manager struct {
	mu       sync.Mutex
	store    Store
	resolver Resolver
	sets     SetSync
	ipsetOK  *bool // nil = unknown
	cfg      Config
	cache    []Resolved
}

func NewManager(st Store, r Resolver, sets SetSync) *Manager {
	if r == nil {
		r = SystemResolver{}
	}
	if sets == nil {
		sets = NewMemorySets()
	}
	m := &Manager{store: st, resolver: r, sets: sets, cfg: DefaultConfig()}
	if st != nil && st.Exists("dns.json") {
		var cfg Config
		if err := st.Load("dns.json", &cfg); err == nil {
			if cfg.VPNResolver == "" {
				cfg.VPNResolver = "tunnel"
			}
			if cfg.DirectResolver == "" {
				cfg.DirectResolver = "system"
			}
			m.cfg = cfg
		}
	}
	return m
}

func (m *Manager) Config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

func (m *Manager) SetConfig(cfg Config) error {
	if cfg.VPNResolver == "" {
		cfg.VPNResolver = "tunnel"
	}
	switch cfg.VPNResolver {
	case "tunnel", "system", "explicit":
	default:
		return fmt.Errorf("vpnResolver must be tunnel, system or explicit")
	}
	switch cfg.DirectResolver {
	case "", "system", "explicit":
	default:
		return fmt.Errorf("directResolver must be system or explicit")
	}
	if cfg.DirectResolver == "" {
		cfg.DirectResolver = "system"
	}
	if cfg.VPNResolver == "explicit" && strings.TrimSpace(cfg.VPNResolverAddr) == "" {
		return fmt.Errorf("vpnResolverAddr is required when vpnResolver=explicit")
	}
	m.mu.Lock()
	cfg.Lists = m.cfg.Lists
	m.cfg = cfg
	st := m.store
	m.mu.Unlock()
	if st != nil {
		return st.Save("dns.json", m.snapshotConfig(), false)
	}
	return nil
}

func (m *Manager) snapshotConfig() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

func (m *Manager) Lists() []List {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]List(nil), m.cfg.Lists...)
}

func (m *Manager) PutList(l List) (List, error) {
	if strings.TrimSpace(l.Name) == "" {
		return List{}, fmt.Errorf("name is required")
	}
	if len(l.Domains) == 0 {
		return List{}, fmt.Errorf("domains is required")
	}
	if l.Action == "" {
		l.Action = "vpn"
	}
	if l.Action != "vpn" && l.Action != "direct" {
		return List{}, fmt.Errorf("action must be vpn or direct")
	}
	l.UpdatedAt = time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for i, x := range m.cfg.Lists {
		if x.ID == l.ID && l.ID != "" {
			m.cfg.Lists[i] = l
			found = true
			break
		}
	}
	if !found {
		if l.ID == "" {
			l.ID = fmt.Sprintf("lst-%d", time.Now().UnixNano())
		}
		m.cfg.Lists = append(m.cfg.Lists, l)
	}
	if m.store != nil {
		_ = m.store.Save("dns.json", m.cfg, false)
	}
	return l, nil
}

func (m *Manager) DeleteList(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []List
	found := false
	for _, x := range m.cfg.Lists {
		if x.ID == id {
			found = true
			continue
		}
		out = append(out, x)
	}
	if !found {
		return fmt.Errorf("not found")
	}
	m.cfg.Lists = out
	if m.store != nil {
		return m.store.Save("dns.json", m.cfg, false)
	}
	return nil
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	ok := false
	if m.ipsetOK != nil {
		ok = *m.ipsetOK
	}
	st := Status{
		Config:         m.cfg,
		Warnings:       m.cfg.Warnings(),
		IPSetAvailable: ok,
		IPSetFallback:  FallbackNote(ok || m.ipsetOK == nil && false),
		Resolved:       append([]Resolved(nil), m.cache...),
	}
	if m.ipsetOK != nil && !ok {
		st.IPSetFallback = FallbackNote(false)
	}
	return st
}

func (m *Manager) SetIPSetAvailable(ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ipsetOK = &ok
}

// Refresh resolves all list domains and syncs ipsets, dropping stale IPs.
func (m *Manager) Refresh(ctx context.Context) ([]Resolved, error) {
	lists := m.Lists()
	var out []Resolved
	var first error
	for _, l := range lists {
		set := SetVPN
		if l.Action == "direct" {
			set = SetDirect
		}
		for _, d := range l.Domains {
			res, err := FollowCNAME(ctx, m.resolver, d, 8)
			if err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			res.ListID = l.ID
			res.Set = set
			out = append(out, res)
		}
	}
	m.mu.Lock()
	m.cache = out
	sets := m.sets
	m.mu.Unlock()

	live := LiveIPs(out, time.Now().UTC())
	for _, set := range []string{SetVPN, SetDirect} {
		if err := SanitizeSetName(set); err != nil {
			return out, err
		}
		ips := live[set]
		if ips == nil {
			ips = []string{}
		}
		if err := sets.Replace(ctx, set, ips, MaxTTL); err != nil && first == nil {
			first = err
		}
	}
	return out, first
}

func (m *Manager) Resolved(listID, domain string) []Resolved {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Resolved
	for _, r := range m.cache {
		if listID != "" && r.ListID != listID {
			continue
		}
		if domain != "" && r.Domain != strings.ToLower(domain) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (m *Manager) Cache() []Resolved {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Resolved(nil), m.cache...)
}

// ResolveOne looks up a single domain and records it in the cache (debug API).
func (m *Manager) ResolveOne(ctx context.Context, domain, listID, action string) (Resolved, error) {
	res, err := FollowCNAME(ctx, m.resolver, domain, 8)
	if err != nil {
		return Resolved{}, err
	}
	res.ListID = listID
	res.Set = SetVPN
	if action == "direct" {
		res.Set = SetDirect
	}
	m.mu.Lock()
	replaced := false
	for i, c := range m.cache {
		if c.Domain == res.Domain && c.Set == res.Set {
			m.cache[i] = res
			replaced = true
			break
		}
	}
	if !replaced {
		m.cache = append(m.cache, res)
	}
	m.mu.Unlock()
	return res, nil
}

// LeakRedirectPlan returns the QWDTT_* nat rules for DNS leak protection.
// It never targets the entire LAN or the router addresses themselves.
func LeakRedirectPlan(leakProtect bool, vpnSources []string, routerIPs []string, dest string, port int) [][]string {
	if !leakProtect {
		return nil
	}
	if port <= 0 {
		port = 53
	}
	if dest == "" {
		return nil
	}
	var rules [][]string
	// owned chain only
	rules = append(rules, []string{"-t", "nat", "-N", "QWDTT_DNS"})
	rules = append(rules, []string{"-t", "nat", "-F", "QWDTT_DNS"})
	for _, rip := range routerIPs {
		rules = append(rules, []string{"-t", "nat", "-A", "QWDTT_DNS", "-d", rip, "-j", "RETURN"})
	}
	for _, src := range vpnSources {
		for _, proto := range []string{"udp", "tcp"} {
			rules = append(rules, []string{
				"-t", "nat", "-A", "QWDTT_DNS",
				"-p", proto, "-s", src, "--dport", "53",
				"-j", "DNAT", "--to-destination", dest,
			})
		}
	}
	return rules
}

// CleanupSets removes only QWDTT_* domain/endpoint sets.
func (m *Manager) CleanupSets(ctx context.Context) error {
	var first error
	for _, set := range []string{SetVPN, SetDirect, SetEndpoint, SetSrcVPN} {
		if err := m.sets.Destroy(ctx, set); err != nil && first == nil {
			first = err
		}
	}
	m.mu.Lock()
	m.cache = nil
	m.mu.Unlock()
	return first
}
