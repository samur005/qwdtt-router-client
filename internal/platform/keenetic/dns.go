package keenetic

import (
	"context"
	"fmt"
	"strings"
)

// DNSPolicy is the leak-protection apply request. Redirects only cover
// QWDTT_SRC_VPN sources, never the whole LAN and never the router addresses.
type DNSPolicy struct {
	LeakProtect bool
	VPNSources  []string // IPv4 of VPN-class devices
	RouterIPs   []string
	Dest        string // host:port of tunnel or explicit resolver
}

func (b *Backend) ApplyDNS(ctx context.Context, p DNSPolicy) error {
	// Always start from a clean owned chain so disable/stop restores Keenetic DNS.
	_ = b.run(ctx, "iptables", "-t", "nat", "-N", "QWDTT_DNS")
	if err := b.run(ctx, "iptables", "-t", "nat", "-F", "QWDTT_DNS"); err != nil {
		// chain may not exist and -N failed earlier; don't touch foreign chains
		return err
	}
	// hook once into PREROUTING
	if _, _, err := b.Runner.Run(ctx, "iptables", "-t", "nat", "-C", "PREROUTING", "-j", "QWDTT_DNS"); err != nil {
		if err := b.run(ctx, "iptables", "-t", "nat", "-A", "PREROUTING", "-j", "QWDTT_DNS"); err != nil {
			return err
		}
	}
	if !p.LeakProtect {
		return nil
	}
	for _, rip := range p.RouterIPs {
		if err := b.run(ctx, "iptables", "-t", "nat", "-A", "QWDTT_DNS", "-d", rip, "-j", "RETURN"); err != nil {
			return err
		}
	}
	if p.Dest == "" {
		return nil
	}
	for _, src := range p.VPNSources {
		for _, proto := range []string{"udp", "tcp"} {
			if err := b.run(ctx, "iptables", "-t", "nat", "-A", "QWDTT_DNS",
				"-p", proto, "-s", src, "--dport", "53",
				"-j", "DNAT", "--to-destination", p.Dest); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *Backend) RollbackDNS(ctx context.Context) {
	_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "nat", "-D", "PREROUTING", "-j", "QWDTT_DNS")
	_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "nat", "-F", "QWDTT_DNS")
	_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "nat", "-X", "QWDTT_DNS")
	_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "mangle", "-F", "QWDTT_PRE")
	_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "mangle", "-X", "QWDTT_PRE")
	_, _, _ = b.Runner.Run(ctx, "iptables", "-t", "mangle", "-D", "PREROUTING", "-j", "QWDTT_PRE")
}

// DomainMarkRules emit mangle rules that mark packets to ipset destinations.
// If ipset is unavailable, fallbackIPs are installed as individual -d rules (capped).
func DomainMarkRules(set string, mark string, fallbackIPs []string, ipsetOK bool) [][]string {
	var rules [][]string
	if ipsetOK {
		rules = append(rules, []string{"-t", "mangle", "-A", "QWDTT_MARK", "-m", "set", "--match-set", set, "dst", "-j", "MARK", "--set-mark", mark})
		return rules
	}
	limit := fallbackIPs
	if len(limit) > maxFallback {
		limit = limit[:maxFallback]
	}
	for _, ip := range limit {
		rules = append(rules, []string{"-t", "mangle", "-A", "QWDTT_MARK", "-d", ip, "-j", "MARK", "--set-mark", mark})
	}
	return rules
}

func FormatDest(addr string, port int) string {
	if addr == "" {
		return ""
	}
	if port <= 0 {
		port = 53
	}
	if strings.Contains(addr, ":") && !strings.HasPrefix(addr, "[") {
		// already host:port
		return addr
	}
	return fmt.Sprintf("%s:%d", addr, port)
}
