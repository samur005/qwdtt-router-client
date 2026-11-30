package routing

import (
	"strings"
	"testing"
	"time"
)

func hasDomain(list []string, want string) bool {
	for _, d := range list {
		if d == want {
			return true
		}
	}
	return false
}

func TestBuiltinPresetsCatalog(t *testing.T) {
	ps := BuiltinPresets()
	ids := map[string]Preset{}
	for _, p := range ps {
		if p.Action != ActionDirect {
			t.Fatalf("%s action %s", p.ID, p.Action)
		}
		if p.Kind != "builtin" {
			t.Fatalf("%s kind", p.ID)
		}
		if err := ValidatePreset(p); err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		ids[p.ID] = p
	}
	for _, id := range []string{PresetLocalPrivate, PresetRUGov, PresetRUBanks, PresetRUServices, PresetRUWhitelist} {
		if _, ok := ids[id]; !ok {
			t.Fatalf("missing preset %s", id)
		}
	}
	local := ids[PresetLocalPrivate]
	for _, c := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"} {
		if !hasDomain(local.CIDRs, c) {
			t.Fatalf("missing cidr %s", c)
		}
	}
	if len(local.Domains) != 0 {
		t.Fatal("local preset is CIDR-only")
	}
	gov := ids[PresetRUGov]
	for _, d := range []string{"gosuslugi.ru", "nalog.gov.ru", "mos.ru", "cbr.ru", "pochta.ru", "rzd.ru", "sfr.gov.ru"} {
		if !hasDomain(gov.Domains, d) {
			t.Fatalf("gov missing %s", d)
		}
	}
	banks := ids[PresetRUBanks]
	for _, d := range []string{"sberbank.ru", "online.sberbank.ru", "tbank.ru", "tinkoff.ru", "vtb.ru", "alfabank.ru", "gazprombank.ru", "raiffeisen.ru", "ozon.ru", "finance.ozon.ru", "yoomoney.ru", "sbp.nspk.ru"} {
		if !hasDomain(banks.Domains, d) {
			t.Fatalf("banks missing %s", d)
		}
	}
	svc := ids[PresetRUServices]
	for _, d := range []string{"yandex.ru", "vk.com", "mail.ru", "max.ru", "ozon.ru", "wildberries.ru", "avito.ru", "kinopoisk.ru", "2gis.ru", "rutube.ru", "dzen.ru"} {
		if !hasDomain(svc.Domains, d) {
			t.Fatalf("services missing %s", d)
		}
	}
}

func TestRUWhitelistCombinesKeyServices(t *testing.T) {
	wl, ok := BuiltinByID(PresetRUWhitelist)
	if !ok {
		t.Fatal("missing ru-whitelist-direct")
	}
	if wl.Priority >= 50 {
		t.Fatalf("whitelist should outrank thematic lists, priority %d", wl.Priority)
	}
	for _, d := range []string{
		"gosuslugi.ru", "vk.com", "max.ru", "mail.ru", "yandex.ru", "dzen.ru",
		"ozon.ru", "wildberries.ru", "avito.ru",
		"sberbank.ru", "tbank.ru", "vtb.ru", "alfabank.ru", "sbp.nspk.ru",
		"rutube.ru", "2gis.ru", "kinopoisk.ru",
	} {
		if !hasDomain(wl.Domains, d) {
			t.Fatalf("whitelist missing %s", d)
		}
	}
}

func TestApplyAndStripPreset(t *testing.T) {
	p, _ := BuiltinByID(PresetLocalPrivate)
	p.Enabled = true
	now := time.Unix(1000, 0).UTC()
	rules := ApplyPreset(nil, p, now)
	if len(rules) != 4 {
		t.Fatalf("rules %d", len(rules))
	}
	for _, r := range rules {
		if err := ValidateRule(r, false); err != nil {
			t.Fatal(err)
		}
		if r.Action != ActionDirect || r.Selector.Type != SelCIDR {
			t.Fatalf("%+v", r)
		}
		if !IsPresetRule(r.ID) || PresetIDFromRule(r.ID) != PresetLocalPrivate {
			t.Fatalf("id %s", r.ID)
		}
	}
	if !PresetEnabled(rules, PresetLocalPrivate) {
		t.Fatal("expected enabled")
	}
	// classify RFC1918 as DIRECT even in vpn-default
	if Classify(rules, "vpn-default", "", "192.168.10.23", "10.0.0.1", "tcp", "443") != ActionDirect {
		t.Fatal("LAN must stay DIRECT")
	}
	rules = StripPreset(rules, PresetLocalPrivate)
	if PresetEnabled(rules, PresetLocalPrivate) || len(rules) != 0 {
		t.Fatalf("%+v", rules)
	}
}

func TestWhitelistMaterializeUsesDomainList(t *testing.T) {
	p, _ := BuiltinByID(PresetRUWhitelist)
	p.Enabled = true
	rules := MaterializeRules(p, time.Now().UTC())
	if len(rules) != 1 || rules[0].Selector.Type != SelDomainList {
		t.Fatalf("%+v", rules)
	}
	if err := ValidateRule(rules[0], false); err != nil {
		t.Fatal(err)
	}
	if len(rules[0].Selector.DomainList) < 15 {
		t.Fatalf("too few domains: %d", len(rules[0].Selector.DomainList))
	}
}

func TestCatalogMarksEnabledFromRules(t *testing.T) {
	p, _ := BuiltinByID(PresetRUWhitelist)
	p.Enabled = true
	rules := ApplyPreset(nil, p, time.Now().UTC())
	cat := CatalogWithState(nil, rules)
	var found bool
	for _, c := range cat {
		if c.ID == PresetRUWhitelist {
			found = c.Enabled
		}
		if c.ID == PresetLocalPrivate && c.Enabled {
			t.Fatal("local should be off")
		}
	}
	if !found {
		t.Fatal("whitelist should be enabled")
	}
}

func TestParseListText(t *testing.T) {
	raw := `
# my list
action: direct
example.com
*.cdn.example.com
10.8.0.0/24
192.168.1.20
0.0.0.0 ads.tracker.test
`
	cidrs, domains, action, err := ParseListText(raw, "vpn")
	if err != nil {
		t.Fatal(err)
	}
	if action != ActionDirect {
		t.Fatalf("action %s", action)
	}
	if !hasDomain(domains, "example.com") || !hasDomain(domains, "cdn.example.com") || !hasDomain(domains, "ads.tracker.test") {
		t.Fatalf("domains %v", domains)
	}
	if !hasDomain(cidrs, "10.8.0.0/24") || !hasDomain(cidrs, "192.168.1.20/32") {
		t.Fatalf("cidrs %v", cidrs)
	}
	if _, _, _, err := ParseListText("not a domain", "direct"); err == nil {
		t.Fatal("expected parse error")
	}
	if _, _, _, err := ParseListText("# only comments", "direct"); err == nil {
		t.Fatal("empty list")
	}
}

func TestToggleDoesNotTouchForeignRules(t *testing.T) {
	foreign := Rule{ID: "user-1", Name: "mine", Enabled: true, Priority: 5, Action: ActionVPN, Selector: Selector{Type: SelIPv4, IPv4: "192.168.10.23"}}
	p, _ := BuiltinByID(PresetLocalPrivate)
	p.Enabled = true
	rules := ApplyPreset([]Rule{foreign}, p, time.Now().UTC())
	if len(rules) < 2 {
		t.Fatal(rules)
	}
	p.Enabled = false
	rules = ApplyPreset(rules, p, time.Now().UTC())
	if len(rules) != 1 || rules[0].ID != "user-1" {
		t.Fatalf("%+v", rules)
	}
}

func TestImportVPNAction(t *testing.T) {
	_, domains, action, err := ParseListText("evil.example\n", "vpn")
	if err != nil || action != ActionVPN || !hasDomain(domains, "evil.example") {
		t.Fatalf("%v %s %v", err, action, domains)
	}
}

func TestWhitelistIsSupersetOfKeyThematicEntries(t *testing.T) {
	wl, _ := BuiltinByID(PresetRUWhitelist)
	// every key token from the product brief must be present as a registrable domain
	needles := []string{"gosuslugi", "vk.com", "max.ru", "mail.ru", "yandex", "ozon.ru", "wildberries", "avito.ru", "sber", "tbank", "vtb.ru", "alfabank", "nspk", "rutube", "2gis", "kinopoisk", "dzen.ru"}
	joined := strings.Join(wl.Domains, " ")
	for _, n := range needles {
		if !strings.Contains(joined, n) {
			t.Fatalf("whitelist text missing %s in %s", n, joined)
		}
	}
}
