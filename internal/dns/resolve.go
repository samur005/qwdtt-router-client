package dns

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

// Resolver looks up A and CNAME records. Tests inject a fake implementation.
type Resolver interface {
	Lookup(ctx context.Context, name string) ([]Record, error)
}

// SystemResolver uses the process resolver (WAN / router resolver on Keenetic).
// It does not implement DoH; DoH/DoT clients bypass this path (see Warnings).
type SystemResolver struct {
	r *net.Resolver
}

func (s SystemResolver) Lookup(ctx context.Context, name string) ([]Record, error) {
	res := s.r
	if res == nil {
		res = net.DefaultResolver
	}
	cname, err := res.LookupCNAME(ctx, name)
	var out []Record
	if err == nil && cname != "" && !strings.EqualFold(strings.TrimSuffix(cname, "."), strings.TrimSuffix(name, ".")) {
		out = append(out, Record{Name: name, Type: "CNAME", CNAME: strings.TrimSuffix(cname, "."), TTL: MinRefresh, Source: "CNAME"})
	}
	ips, err := res.LookupIP(ctx, "ip4", name)
	if err != nil && len(out) == 0 {
		return nil, err
	}
	for _, ip := range ips {
		if ip.To4() == nil {
			continue
		}
		out = append(out, Record{Name: name, Type: "A", IP: ip.String(), TTL: MinRefresh, Source: "A"})
	}
	return out, nil
}

// StaticResolver is a test double and an in-process cache seed.
type StaticResolver struct {
	Records map[string][]Record
	Err     error
}

func (s StaticResolver) Lookup(_ context.Context, name string) ([]Record, error) {
	if s.Err != nil {
		return nil, s.Err
	}
	rec, ok := s.Records[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("NXDOMAIN: %s", name)
	}
	return rec, nil
}

// FollowCNAME collects all A records along the CNAME chain (CDN may return many IPs).
func FollowCNAME(ctx context.Context, r Resolver, name string, maxHops int) (Resolved, error) {
	name = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(name)), ".")
	if name == "" {
		return Resolved{}, fmt.Errorf("empty domain")
	}
	if maxHops <= 0 {
		maxHops = 8
	}
	seen := map[string]bool{}
	var recs []Record
	var ips []string
	minTTL := MaxTTL
	cur := name
	for hop := 0; hop < maxHops; hop++ {
		if seen[cur] {
			break
		}
		seen[cur] = true
		got, err := r.Lookup(ctx, cur)
		if err != nil {
			if len(recs) == 0 {
				return Resolved{}, err
			}
			break
		}
		var next string
		for _, rec := range got {
			if rec.TTL <= 0 {
				rec.TTL = MinRefresh
			}
			if rec.TTL < minTTL {
				minTTL = rec.TTL
			}
			recs = append(recs, rec)
			if rec.Type == "A" && rec.IP != "" {
				if !contains(ips, rec.IP) {
					ips = append(ips, rec.IP)
				}
			}
			if rec.Type == "CNAME" && rec.CNAME != "" {
				next = strings.TrimSuffix(strings.ToLower(rec.CNAME), ".")
			}
		}
		if next == "" || next == cur {
			break
		}
		cur = next
	}
	if minTTL < MinRefresh {
		minTTL = MinRefresh
	}
	if minTTL > MaxTTL {
		minTTL = MaxTTL
	}
	now := time.Now().UTC()
	return Resolved{
		Domain:    name,
		IPs:       ips,
		Records:   recs,
		TTL:       int(minTTL.Seconds()),
		ExpiresAt: now.Add(minTTL),
		UpdatedAt: now,
	}, nil
}

func ClampTTL(d time.Duration) time.Duration {
	if d < MinRefresh {
		return MinRefresh
	}
	if d > MaxTTL {
		return MaxTTL
	}
	return d
}

func contains(in []string, v string) bool {
	for _, x := range in {
		if x == v {
			return true
		}
	}
	return false
}
