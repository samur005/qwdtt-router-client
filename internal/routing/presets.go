package routing

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Built-in preset IDs.
const (
	PresetLocalPrivate   = "local-private-direct"
	PresetRUGov          = "ru-gov-direct"
	PresetRUBanks        = "ru-banks-direct"
	PresetRUServices     = "ru-services-direct"
	PresetRUWhitelist    = "ru-whitelist-direct"
	PresetIDPrefix       = "preset:"
	PresetRulePrefix     = "preset:"
)

// Preset is a named bundle of CIDR and/or domain rules with a single action.
type Preset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Action      Action   `json:"action"`
	Kind        string   `json:"kind"` // builtin | custom
	Enabled     bool     `json:"enabled"`
	Priority    int      `json:"priority"`
	CIDRs       []string `json:"cidrs,omitempty"`
	Domains     []string `json:"domains,omitempty"`
	SourceURL   string   `json:"sourceUrl,omitempty"`
	Editable    bool     `json:"editable"`
}

// BuiltinPresets returns the built-in DIRECT (and documented) presets.
// Definitions are copied so callers can toggle Enabled without mutating the catalog.
func BuiltinPresets() []Preset {
	src := []Preset{
		{
			ID:       PresetLocalPrivate,
			Name:     "Локальные и частные сети",
			Description: "RFC1918 (10/8, 172.16/12, 192.168/16) и link-local 169.254/16 — всегда напрямую, чтобы LAN и APIPA не уходили в туннель при режиме «VPN по умолчанию».",
			Action:   ActionDirect,
			Kind:     "builtin",
			Priority: 10,
			CIDRs:    []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"},
		},
		{
			ID:       PresetRUGov,
			Name:     "Госуслуги и госсервисы РФ",
			Description: "Порталы государства: Госуслуги, ФНС, мэрия Москвы, ЦБ, Почта России, РЖД, СФР и соседние домены .gov.ru.",
			Action:   ActionDirect,
			Kind:     "builtin",
			Priority: 50,
			Domains:  ruGovDomains(),
		},
		{
			ID:       PresetRUBanks,
			Name:     "Банки и платежи РФ",
			Description: "Сбер, Т-Банк, ВТБ, Альфа, Газпромбанк, Райффайзен, Ozon Финансы, ЮMoney, СБП (НСПК).",
			Action:   ActionDirect,
			Kind:     "builtin",
			Priority: 55,
			Domains:  ruBankDomains(),
		},
		{
			ID:       PresetRUServices,
			Name:     "Популярные сервисы РФ",
			Description: "Яндекс, VK, MAX, Mail.ru, Ozon, Wildberries, Avito, Кинопоиск, 2GIS, Rutube, Дзен.",
			Action:   ActionDirect,
			Kind:     "builtin",
			Priority: 60,
			Domains:  ruServiceDomains(),
		},
		{
			ID:       PresetRUWhitelist,
			Name:     "Белые списки РФ",
			Description: "Единый готовый белый список: ключевые госуслуги, банки и платежи, VK, MAX/Mail, Яндекс, Ozon, Wildberries, Avito, Rutube, 2GIS, Кинопоиск, Дзен — всё напрямую одним переключателем.",
			Action:   ActionDirect,
			Kind:     "builtin",
			Priority: 40,
			Domains:  ruWhitelistDomains(),
		},
	}
	out := make([]Preset, len(src))
	copy(out, src)
	for i := range out {
		out[i].Domains = append([]string(nil), src[i].Domains...)
		out[i].CIDRs = append([]string(nil), src[i].CIDRs...)
	}
	return out
}

func ruGovDomains() []string {
	return uniqueSorted([]string{
		"gosuslugi.ru", "www.gosuslugi.ru", "gu-st.ru",
		"nalog.gov.ru", "www.nalog.gov.ru", "nalog.ru",
		"mos.ru", "www.mos.ru",
		"cbr.ru", "www.cbr.ru",
		"pochta.ru", "www.pochta.ru",
		"rzd.ru", "www.rzd.ru", "pass.rzd.ru",
		"sfr.gov.ru", "www.sfr.gov.ru",
		"gov.ru", "government.ru", "kremlin.ru",
		"mvd.ru", "www.mvd.ru",
		"edu.gov.ru", "minzdrav.gov.ru", "culture.gov.ru",
		"gu.spb.ru", "mosreg.ru",
	})
}

func ruBankDomains() []string {
	return uniqueSorted([]string{
		"sberbank.ru", "www.sberbank.ru", "online.sberbank.ru", "sber.ru", "www.sber.ru",
		"tbank.ru", "www.tbank.ru", "tinkoff.ru", "www.tinkoff.ru", "id.tinkoff.ru",
		"vtb.ru", "www.vtb.ru", "online.vtb.ru",
		"alfabank.ru", "www.alfabank.ru", "online.alfabank.ru",
		"gazprombank.ru", "www.gazprombank.ru",
		"raiffeisen.ru", "www.raiffeisen.ru",
		"ozon.ru", "finance.ozon.ru",
		"yoomoney.ru", "www.yoomoney.ru",
		"sbp.nspk.ru", "nspk.ru", "www.nspk.ru",
	})
}

func ruServiceDomains() []string {
	return uniqueSorted([]string{
		"yandex.ru", "ya.ru", "yandex.net", "yandex.com",
		"dzen.ru", "www.dzen.ru",
		"vk.com", "vk.ru", "vk.me", "m.vk.com",
		"mail.ru", "www.mail.ru", "ok.ru", "www.ok.ru",
		"max.ru", "www.max.ru",
		"ozon.ru", "www.ozon.ru",
		"wildberries.ru", "www.wildberries.ru", "wb.ru",
		"avito.ru", "www.avito.ru",
		"kinopoisk.ru", "www.kinopoisk.ru",
		"2gis.ru", "www.2gis.ru", "2gis.com",
		"rutube.ru", "www.rutube.ru",
	})
}

// ruWhitelistDomains is the union of key entries from the thematic DIRECT lists,
// intended to be turned on with a single switch.
func ruWhitelistDomains() []string {
	return uniqueSorted([]string{
		"gosuslugi.ru", "www.gosuslugi.ru", "nalog.gov.ru", "mos.ru", "cbr.ru",
		"pochta.ru", "rzd.ru", "sfr.gov.ru", "gov.ru",
		"sberbank.ru", "online.sberbank.ru", "sber.ru",
		"tbank.ru", "tinkoff.ru", "id.tinkoff.ru",
		"vtb.ru", "alfabank.ru", "gazprombank.ru",
		"yoomoney.ru", "sbp.nspk.ru", "nspk.ru", "finance.ozon.ru",
		"yandex.ru", "ya.ru", "yandex.net", "dzen.ru",
		"vk.com", "vk.ru", "vk.me",
		"mail.ru", "ok.ru", "max.ru",
		"ozon.ru", "wildberries.ru", "wb.ru", "avito.ru",
		"kinopoisk.ru", "2gis.ru", "rutube.ru",
	})
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range in {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(d, "*.")
		d = strings.TrimSuffix(d, ".")
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func BuiltinByID(id string) (Preset, bool) {
	for _, p := range BuiltinPresets() {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

func IsBuiltinID(id string) bool {
	_, ok := BuiltinByID(id)
	return ok
}

func PresetRuleID(presetID string, kind string, key string) string {
	key = strings.ReplaceAll(key, "/", "_")
	key = strings.ReplaceAll(key, ":", "_")
	return PresetRulePrefix + presetID + ":" + kind + ":" + key
}

func IsPresetRule(id string) bool {
	return strings.HasPrefix(id, PresetRulePrefix)
}

func PresetIDFromRule(ruleID string) string {
	if !IsPresetRule(ruleID) {
		return ""
	}
	rest := strings.TrimPrefix(ruleID, PresetRulePrefix)
	parts := strings.Split(rest, ":")
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

// MaterializeRules builds routing-engine rules for a preset (CIDR + one domainList).
func MaterializeRules(p Preset, now time.Time) []Rule {
	var rules []Rule
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, cidr := range p.CIDRs {
		rules = append(rules, Rule{
			ID:       PresetRuleID(p.ID, "cidr", cidr),
			Name:     p.Name + " · " + cidr,
			Enabled:  p.Enabled,
			Priority: p.Priority,
			Action:   p.Action,
			Selector: Selector{Type: SelCIDR, CIDR: cidr},
			Comment:  "preset:" + p.ID,
			UpdatedAt: now,
		})
	}
	if len(p.Domains) > 0 {
		rules = append(rules, Rule{
			ID:       PresetRuleID(p.ID, "domains", "list"),
			Name:     p.Name + " · домены",
			Enabled:  p.Enabled,
			Priority: p.Priority,
			Action:   p.Action,
			Selector: Selector{Type: SelDomainList, DomainList: append([]string(nil), p.Domains...)},
			Comment:  "preset:" + p.ID,
			UpdatedAt: now,
		})
	}
	return rules
}

// ApplyPreset inserts or replaces all rules belonging to the preset.
func ApplyPreset(rules []Rule, p Preset, now time.Time) []Rule {
	out := StripPreset(rules, p.ID)
	if !p.Enabled {
		return out
	}
	return append(out, MaterializeRules(p, now)...)
}

// StripPreset removes rules produced by the given preset id.
func StripPreset(rules []Rule, presetID string) []Rule {
	var out []Rule
	for _, r := range rules {
		if PresetIDFromRule(r.ID) == presetID || r.Comment == "preset:"+presetID {
			continue
		}
		out = append(out, r)
	}
	return out
}

func PresetEnabled(rules []Rule, presetID string) bool {
	for _, r := range rules {
		if (PresetIDFromRule(r.ID) == presetID || r.Comment == "preset:"+presetID) && r.Enabled {
			return true
		}
	}
	return false
}

func DomainListIDs(p Preset) string { return "preset-list-" + p.ID }

// CatalogWithState merges built-in presets and custom ones, marking Enabled from rules.
func CatalogWithState(custom []Preset, rules []Rule) []Preset {
	seen := map[string]bool{}
	var out []Preset
	for _, p := range BuiltinPresets() {
		p.Enabled = PresetEnabled(rules, p.ID)
		p.Editable = false
		out = append(out, p)
		seen[p.ID] = true
	}
	for _, p := range custom {
		if seen[p.ID] {
			continue
		}
		if p.Kind == "" {
			p.Kind = "custom"
		}
		p.Enabled = PresetEnabled(rules, p.ID)
		p.Editable = true
		out = append(out, p)
		seen[p.ID] = true
	}
	return out
}

func ValidatePreset(p Preset) error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("id and name are required")
	}
	if p.Action != ActionDirect && p.Action != ActionVPN {
		return fmt.Errorf("action must be vpn or direct")
	}
	if len(p.CIDRs) == 0 && len(p.Domains) == 0 {
		return fmt.Errorf("preset must contain domains or CIDRs")
	}
	return nil
}
