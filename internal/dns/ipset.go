package dns

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// SetSync applies resolved addresses to named ipsets (or a fallback).
type SetSync interface {
	Available(ctx context.Context) bool
	Replace(ctx context.Context, set string, ips []string, timeout time.Duration) error
	Destroy(ctx context.Context, set string) error
}

// MemorySets is the in-process fallback when the ipset binary/module is missing.
type MemorySets struct {
	mu   sync.Mutex
	sets map[string]map[string]time.Time
}

func NewMemorySets() *MemorySets {
	return &MemorySets{sets: map[string]map[string]time.Time{}}
}

func (m *MemorySets) Available(context.Context) bool { return true }

func (m *MemorySets) Replace(_ context.Context, set string, ips []string, timeout time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sets[set] == nil {
		m.sets[set] = map[string]time.Time{}
	}
	exp := time.Now().Add(timeout)
	keep := map[string]bool{}
	for _, ip := range ips {
		m.sets[set][ip] = exp
		keep[ip] = true
	}
	for ip := range m.sets[set] {
		if !keep[ip] {
			delete(m.sets[set], ip)
		}
	}
	return nil
}

func (m *MemorySets) Destroy(_ context.Context, set string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sets, set)
	return nil
}

func (m *MemorySets) Members(set string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var out []string
	for ip, exp := range m.sets[set] {
		if now.After(exp) {
			delete(m.sets[set], ip)
			continue
		}
		out = append(out, ip)
	}
	sort.Strings(out)
	return out
}

// LiveIPs returns the union of IPs that are still within TTL for the given resolved set.
func LiveIPs(items []Resolved, now time.Time) map[string][]string {
	out := map[string][]string{}
	for _, r := range items {
		if now.After(r.ExpiresAt) {
			continue
		}
		set := r.Set
		if set == "" {
			set = SetVPN
		}
		for _, ip := range r.IPs {
			if !contains(out[set], ip) {
				out[set] = append(out[set], ip)
			}
		}
	}
	return out
}

// PlanReplace computes members that should be present after a sync (stale IPs dropped).
func PlanReplace(prev, next []string) (add, del []string) {
	have := map[string]bool{}
	want := map[string]bool{}
	for _, p := range prev {
		have[p] = true
	}
	for _, n := range next {
		want[n] = true
		if !have[n] {
			add = append(add, n)
		}
	}
	for _, p := range prev {
		if !want[p] {
			del = append(del, p)
		}
	}
	sort.Strings(add)
	sort.Strings(del)
	return add, del
}

func FallbackNote(available bool) string {
	if available {
		return ""
	}
	return "ipset недоступен на этой прошивке: адреса доменов хранятся в процессе и применяются отдельными правилами iptables -d (с ограничением числа записей). После рестарта процесса набор нужно собрать заново."
}

func SanitizeSetName(name string) error {
	switch name {
	case SetVPN, SetDirect, SetEndpoint, SetSrcVPN:
		return nil
	default:
		if !strings.HasPrefix(name, "QWDTT_") {
			return fmt.Errorf("refusing to touch non-QWDTT ipset %q", name)
		}
		return nil
	}
}
