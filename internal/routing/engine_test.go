package routing

import "testing"

func TestSortAndClassify(t *testing.T) {
	rules := []Rule{
		{ID: "1", Name: "wide", Enabled: true, Priority: 100, Action: ActionVPN, Selector: Selector{Type: SelCIDR, CIDR: "192.168.10.0/24"}},
		{ID: "2", Name: "host", Enabled: true, Priority: 10, Action: ActionDirect, Selector: Selector{Type: SelIPv4, IPv4: "192.168.10.23"}},
		{ID: "3", Name: "off", Enabled: false, Priority: 1, Action: ActionVPN, Selector: Selector{Type: SelIPv4, IPv4: "192.168.10.23"}},
	}
	sorted := SortByPriority(rules)
	if sorted[0].ID != "3" || sorted[1].ID != "2" {
		t.Fatalf("%+v", sorted)
	}
	if got := Classify(rules, "vpn-default", "", "192.168.10.23", "1.2.3.4", "tcp", "443"); got != ActionDirect {
		t.Fatalf("got %s", got)
	}
	if got := Classify(rules, "vpn-default", "", "192.168.10.24", "1.2.3.4", "tcp", "443"); got != ActionVPN {
		t.Fatalf("got %s", got)
	}
	if got := Classify(rules, "direct-default", "", "10.1.30.5", "1.2.3.4", "tcp", "80"); got != ActionDirect {
		t.Fatalf("got %s", got)
	}
}

func TestValidateIPv6Disabled(t *testing.T) {
	r := Rule{Name: "v6", Enabled: true, Action: ActionVPN, Selector: Selector{Type: SelIPv6, IPv6: "::1"}}
	if err := ValidateRule(r, false); err == nil {
		t.Fatal("expected ipv6 error")
	}
	r.Enabled = false
	if err := ValidateRule(r, false); err != nil {
		t.Fatal(err)
	}
}

func TestPortRange(t *testing.T) {
	r := Rule{Name: "https", Enabled: true, Priority: 5, Action: ActionVPN, Selector: Selector{Type: SelProtocolPort, Protocol: "tcp", Port: "1000-2000"}}
	if err := ValidateRule(r, false); err != nil {
		t.Fatal(err)
	}
	if Classify([]Rule{r}, "direct-default", "", "1.1.1.1", "8.8.8.8", "tcp", "1500") != ActionVPN {
		t.Fatal()
	}
	if Classify([]Rule{r}, "direct-default", "", "1.1.1.1", "8.8.8.8", "tcp", "80") != ActionDirect {
		t.Fatal()
	}
}
