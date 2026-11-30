package servers

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"
)

// Dialer is a testable TCP/UDP dialer.
type Dialer func(ctx context.Context, network, address string) (net.Conn, error)

// LookupIP is a testable resolver.
type LookupIP func(ctx context.Context, host string) ([]net.IP, error)

type ProbeResult struct {
	Reachable     bool
	LatencyMS     *int64
	ResolvedAddrs []string
	Method        string
	Error         string
	At            time.Time
}

// Probe performs a real reachability check. It never invents a latency:
// LatencyMS is set only when a TCP handshake completes or the peer sends RST
// (connection refused still proves the host answered, and the RTT is real).
// A bare timeout is reported as unreachable with no latency.
func Probe(ctx context.Context, host string, ports []int, timeout time.Duration, lookup LookupIP, dial Dialer) ProbeResult {
	res := ProbeResult{At: time.Now().UTC()}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	if lookup == nil {
		lookup = func(ctx context.Context, h string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", h)
		}
	}
	if dial == nil {
		var d net.Dialer
		dial = d.DialContext
	}
	ips, err := lookup(ctx, host)
	if err != nil {
		res.Error = "resolve: " + err.Error()
		return res
	}
	for _, ip := range ips {
		res.ResolvedAddrs = append(res.ResolvedAddrs, ip.String())
	}
	if len(ips) == 0 {
		res.Error = "no addresses"
		return res
	}
	if len(ports) == 0 {
		ports = []int{56002, 56000}
	}

	var lastErr string
	for _, ip := range ips {
		if ip.To4() == nil {
			continue
		}
		for _, port := range ports {
			if port <= 0 {
				continue
			}
			addr := net.JoinHostPort(ip.String(), strconv.Itoa(port))
			cctx, cancel := context.WithTimeout(ctx, timeout)
			start := time.Now()
			conn, err := dial(cctx, "tcp", addr)
			rtt := time.Since(start)
			cancel()
			if err == nil {
				_ = conn.Close()
				ms := rtt.Milliseconds()
				res.Reachable = true
				res.LatencyMS = &ms
				res.Method = "tcp/" + strconv.Itoa(port)
				return res
			}
			if isRefused(err) {
				ms := rtt.Milliseconds()
				res.Reachable = true
				res.LatencyMS = &ms
				res.Method = "tcp-refused/" + strconv.Itoa(port)
				return res
			}
			lastErr = err.Error()
		}
	}
	if lastErr == "" {
		lastErr = "no response within timeout"
	}
	res.Error = lastErr
	res.Method = "tcp-timeout"
	return res
}

func isRefused(err error) bool {
	if err == nil {
		return false
	}
	if op, ok := err.(*net.OpError); ok {
		err = op.Err
	}
	s := err.Error()
	return contains(s, "connection refused") || contains(s, "connect: refused")
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func PortsOf(s Server) []int {
	var p []int
	if s.ListenPort != 0 && s.ListenPort != 9000 {
		p = append(p, s.ListenPort)
	}
	// admin/direct is typically 56002 and may be TCP; DTLS/WG are UDP and
	// a TCP probe there usually yields "connection refused" (still a real RTT)
	// or a timeout if filtered.
	p = append(p, 56002)
	if s.DTLSPort != 0 {
		p = append(p, s.DTLSPort)
	}
	if s.WGPort != 0 {
		p = append(p, s.WGPort)
	}
	return uniqueInts(p)
}

func uniqueInts(in []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, v := range in {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func ApplyProbe(s *Server, r ProbeResult) {
	s.LastCheckAt = &r.At
	s.ResolvedAddrs = r.ResolvedAddrs
	s.ProbeMethod = r.Method
	s.LastCheckErr = r.Error
	if r.Reachable {
		v := true
		s.Reachable = &v
		s.LatencyMS = r.LatencyMS
	} else {
		v := false
		s.Reachable = &v
		s.LatencyMS = nil
	}
}

func FormatProbeError(host string, r ProbeResult) string {
	if r.Error == "" {
		return ""
	}
	return fmt.Sprintf("%s: %s", host, r.Error)
}
