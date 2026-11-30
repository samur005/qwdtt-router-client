package devices

import (
	"testing"
	"time"
)

func TestParseARPAndNeighAndLeases(t *testing.T) {
	arp := `IP address       HW type     Flags       HW address            Mask     Device
192.168.10.23    0x1         0x2         AA-BB-CC-DD-EE-FF     *        br0
192.168.10.1     0x1         0x2         11:22:33:44:55:66     *        br0
10.1.30.8        0x1         0x2         22:22:22:22:22:22     *        br1
1.2.3.4          0x1         0x2         33:33:33:33:33:33     *        eth3
192.168.10.99    0x1         0x0         00:00:00:00:00:00     *        br0
`
	ifaces := map[string]bool{"br0": true, "br1": true}
	got := ParseARP(arp, ifaces)
	if len(got) != 3 {
		t.Fatalf("arp %d %+v", len(got), got)
	}
	if got[0].MAC != "aa:bb:cc:dd:ee:ff" || got[0].Interface != "br0" {
		t.Fatalf("%+v", got[0])
	}

	neigh := `192.168.10.23 dev br0 lladdr aa:bb:cc:dd:ee:ff REACHABLE
fe80::1 dev br0 lladdr aa:bb:cc:dd:ee:ff STALE
10.1.30.9 dev br1 lladdr ab:cd:ef:01:23:45 DELAY
8.8.8.8 dev eth3 lladdr de:ad:be:ef:00:01 REACHABLE
192.168.10.50 dev br0 FAILED
`
	ng := ParseNeigh(neigh, ifaces)
	if len(ng) != 3 { // two v4 + one v6 on br0/br1
		t.Fatalf("neigh %d %+v", len(ng), ng)
	}

	leases := `1764547200 aa:bb:cc:dd:ee:ff 192.168.10.23 laptop 01:aa:bb:cc:dd:ee:ff
1764547200 22:22:22:22:22:22 10.1.30.8 * *
`
	ls := ParseDnsmasqLeases(leases)
	if len(ls) != 2 || ls[0].Hostname != "laptop" || ls[0].Source != "dhcp-observed" {
		t.Fatalf("%+v", ls)
	}
	if ls[1].Hostname != "" {
		t.Fatalf("star hostname: %+v", ls[1])
	}
}

func TestMergePreservesManual(t *testing.T) {
	now := time.Now().UTC()
	existing := []Device{{
		ID: "mac-aabbccddeeff", Name: "Мой ноут", MAC: "aa:bb:cc:dd:ee:ff",
		IPv4: []string{"192.168.10.20"}, Manual: true, Source: "manual", Policy: "vpn", Comment: "keep",
	}}
	disc := []Device{{
		MAC: "aa:bb:cc:dd:ee:ff", IPv4: []string{"192.168.10.23"}, Interface: "br0",
		Hostname: "laptop", Source: "dhcp-observed", LastSeen: now,
	}}
	got := MergeDevices(existing, disc, now)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	d := got[0]
	if d.Name != "Мой ноут" || d.Comment != "keep" || d.Policy != "vpn" || !d.Manual {
		t.Fatalf("%+v", d)
	}
	if d.IPv4[0] != "192.168.10.20" || d.IPv4[1] != "192.168.10.23" {
		t.Fatalf("ips %v", d.IPv4)
	}
	if d.Hostname != "laptop" || d.Interface != "br0" {
		t.Fatalf("%+v", d)
	}
}

func TestCanonicalMAC(t *testing.T) {
	if CanonicalMAC("AA-BB-CC-DD-EE-FF") != "aa:bb:cc:dd:ee:ff" {
		t.Fatal(CanonicalMAC("AA-BB-CC-DD-EE-FF"))
	}
}
