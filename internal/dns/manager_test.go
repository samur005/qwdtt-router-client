package dns

import (
	"context"
	"testing"
	"time"
)

func TestFollowCNAMECollectsAllA(t *testing.T) {
	r := StaticResolver{Records: map[string][]Record{
		"cdn.example.com": {
			{Name: "cdn.example.com", Type: "CNAME", CNAME: "edge.cdn.net", TTL: 20 * time.Second, Source: "CNAME"},
		},
		"edge.cdn.net": {
			{Name: "edge.cdn.net", Type: "A", IP: "203.0.113.10", TTL: 60 * time.Second, Source: "A"},
			{Name: "edge.cdn.net", Type: "A", IP: "203.0.113.11", TTL: 60 * time.Second, Source: "A"},
		},
	}}
	got, err := FollowCNAME(context.Background(), r, "cdn.example.com", 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.IPs) != 2 {
		t.Fatalf("ips %v", got.IPs)
	}
	// TTL 20s is clamped to MinRefresh (30s)
	if got.TTL != int(MinRefresh.Seconds()) {
		t.Fatalf("ttl %d", got.TTL)
	}
	if len(got.Records) != 3 {
		t.Fatalf("records %d", len(got.Records))
	}
}

func TestLiveIPsDropsStale(t *testing.T) {
	now := time.Now().UTC()
	items := []Resolved{
		{Domain: "a.test", IPs: []string{"1.1.1.1", "1.0.0.1"}, Set: SetVPN, ExpiresAt: now.Add(time.Minute)},
		{Domain: "old.test", IPs: []string{"9.9.9.9"}, Set: SetVPN, ExpiresAt: now.Add(-time.Second)},
		{Domain: "b.test", IPs: []string{"8.8.8.8"}, Set: SetDirect, ExpiresAt: now.Add(time.Minute)},
	}
	live := LiveIPs(items, now)
	if contains(live[SetVPN], "9.9.9.9") {
		t.Fatal("stale IP must be removed")
	}
	if !contains(live[SetVPN], "1.1.1.1") || !contains(live[SetDirect], "8.8.8.8") {
		t.Fatalf("%v", live)
	}
}

func TestPlanReplace(t *testing.T) {
	add, del := PlanReplace([]string{"1.1.1.1", "2.2.2.2"}, []string{"2.2.2.2", "3.3.3.3"})
	if len(add) != 1 || add[0] != "3.3.3.3" || len(del) != 1 || del[0] != "1.1.1.1" {
		t.Fatalf("add=%v del=%v", add, del)
	}
}

func TestManagerRefreshSyncsSets(t *testing.T) {
	mem := NewMemorySets()
	r := StaticResolver{Records: map[string][]Record{
		"vpn.test":    {{Type: "A", IP: "10.1.2.3", TTL: time.Minute, Source: "A"}},
		"direct.test": {{Type: "A", IP: "10.9.9.9", TTL: time.Minute, Source: "A"}},
	}}
	m := NewManager(nil, r, mem)
	if _, err := m.PutList(List{Name: "v", Action: "vpn", Domains: []string{"vpn.test"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.PutList(List{Name: "d", Action: "direct", Domains: []string{"direct.test"}}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if mem.Members(SetVPN)[0] != "10.1.2.3" {
		t.Fatalf("%v", mem.Members(SetVPN))
	}
	if mem.Members(SetDirect)[0] != "10.9.9.9" {
		t.Fatalf("%v", mem.Members(SetDirect))
	}
	// refresh without the stale domain: delete list and refresh
	id := m.Lists()[0].ID
	if err := m.DeleteList(id); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(mem.Members(SetVPN)) != 0 {
		t.Fatalf("expected stale dropped, got %v", mem.Members(SetVPN))
	}
}

func TestLeakRedirectPlanSkipsWholeLANAndRouter(t *testing.T) {
	rules := LeakRedirectPlan(true, []string{"192.168.10.23"}, []string{"192.168.10.1", "10.1.30.1"}, "10.7.0.1:53", 53)
	if len(rules) == 0 {
		t.Fatal("expected rules")
	}
	joined := ""
	for _, r := range rules {
		line := ""
		for _, a := range r {
			line += a + " "
		}
		joined += line + "\n"
		if contains(r, "-F") && !contains(r, "QWDTT_DNS") {
			t.Fatalf("global flush: %v", r)
		}
	}
	if !containsString(joined, "QWDTT_DNS") {
		t.Fatal("must use owned chain")
	}
	if !containsString(joined, "192.168.10.23") {
		t.Fatal("vpn source")
	}
	if !containsString(joined, "-d 192.168.10.1 -j RETURN") {
		t.Fatal("router exemption")
	}
	if LeakRedirectPlan(false, []string{"192.168.10.23"}, nil, "10.7.0.1:53", 53) != nil {
		t.Fatal("disabled")
	}
}

func TestSanitizeSetName(t *testing.T) {
	if err := SanitizeSetName("QWDTT_DOM_VPN"); err != nil {
		t.Fatal(err)
	}
	if err := SanitizeSetName("HRNEO_CONNMARK"); err == nil {
		t.Fatal("must refuse foreign set")
	}
}

func TestWarningsAlwaysIncludeDoH(t *testing.T) {
	if len(DefaultConfig().Warnings()) == 0 {
		t.Fatal()
	}
}

func containsString(s, sub string) bool { return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (func() bool { return indexOf(s, sub) >= 0 })()) }
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
