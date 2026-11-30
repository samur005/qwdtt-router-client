package routing

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type Action string

const (
	ActionVPN    Action = "vpn"
	ActionDirect Action = "direct"
)

type SelectorType string

const (
	SelDevice       SelectorType = "device"
	SelMAC          SelectorType = "mac"
	SelIPv4         SelectorType = "ipv4"
	SelIPv6         SelectorType = "ipv6"
	SelCIDR         SelectorType = "cidr"
	SelDomain       SelectorType = "domain"
	SelDomainList   SelectorType = "domainList"
	SelProtocolPort SelectorType = "protocolPort"
)

type Selector struct {
	Type       SelectorType `json:"type"`
	DeviceID   string       `json:"deviceId,omitempty"`
	MAC        string       `json:"mac,omitempty"`
	IPv4       string       `json:"ipv4,omitempty"`
	IPv6       string       `json:"ipv6,omitempty"`
	CIDR       string       `json:"cidr,omitempty"`
	Domain     string       `json:"domain,omitempty"`
	DomainList []string     `json:"domainList,omitempty"`
	Protocol   string       `json:"protocol,omitempty"`
	Port       string       `json:"port,omitempty"`
}

type Rule struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	Priority  int       `json:"priority"`
	Action    Action    `json:"action"`
	Selector  Selector  `json:"selector"`
	Comment   string    `json:"comment,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SortByPriority returns a copy ordered by Priority ascending, then specificity.
func SortByPriority(rules []Rule) []Rule {
	out := append([]Rule(nil), rules...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return specificity(out[i].Selector) > specificity(out[j].Selector)
	})
	return out
}

func specificity(s Selector) int {
	switch s.Type {
	case SelIPv4, SelIPv6:
		return 50
	case SelMAC, SelDevice:
		return 40
	case SelCIDR:
		return 30
	case SelDomain, SelDomainList:
		return 20
	case SelProtocolPort:
		return 10
	default:
		return 0
	}
}

func ValidateRule(r Rule, ipv6Allowed bool) error {
	if r.Name == "" {
		return fmt.Errorf("name is required")
	}
	if r.Action != ActionVPN && r.Action != ActionDirect {
		return fmt.Errorf("action must be vpn or direct")
	}
	if r.Selector.Type == SelIPv6 && !ipv6Allowed && r.Enabled {
		return fmt.Errorf("ipv6_not_supported_in_raw")
	}
	switch r.Selector.Type {
	case SelDevice:
		if r.Selector.DeviceID == "" {
			return fmt.Errorf("deviceId is required")
		}
	case SelMAC:
		if r.Selector.MAC == "" {
			return fmt.Errorf("mac is required")
		}
	case SelIPv4:
		if r.Selector.IPv4 == "" {
			return fmt.Errorf("ipv4 is required")
		}
	case SelIPv6:
		if r.Selector.IPv6 == "" {
			return fmt.Errorf("ipv6 is required")
		}
	case SelCIDR:
		if r.Selector.CIDR == "" {
			return fmt.Errorf("cidr is required")
		}
	case SelDomain:
		if r.Selector.Domain == "" {
			return fmt.Errorf("domain is required")
		}
	case SelDomainList:
		if len(r.Selector.DomainList) == 0 {
			return fmt.Errorf("domainList is required")
		}
	case SelProtocolPort:
		p := strings.ToLower(r.Selector.Protocol)
		if p != "tcp" && p != "udp" {
			return fmt.Errorf("protocol must be tcp or udp")
		}
		if r.Selector.Port == "" {
			return fmt.Errorf("port is required")
		}
	default:
		return fmt.Errorf("unknown selector type")
	}
	return nil
}

// Classify returns the action for a packet described by src MAC/IPv4, dst, proto/port.
// Only enabled rules after SortByPriority are considered; first match wins.
func Classify(rules []Rule, mode string, srcMAC, srcIPv4, dst, proto, port string) Action {
	def := ActionDirect
	if mode == "vpn-default" {
		def = ActionVPN
	}
	for _, r := range SortByPriority(rules) {
		if !r.Enabled {
			continue
		}
		if match(r.Selector, srcMAC, srcIPv4, dst, proto, port) {
			return r.Action
		}
	}
	if mode == "exceptions-only" {
		return ActionDirect
	}
	return def
}

func match(s Selector, srcMAC, srcIPv4, dst, proto, port string) bool {
	switch s.Type {
	case SelMAC:
		return strings.EqualFold(s.MAC, srcMAC)
	case SelIPv4:
		return s.IPv4 == srcIPv4
	case SelCIDR:
		return cidrContains(s.CIDR, srcIPv4) || cidrContains(s.CIDR, dst)
	case SelDomain, SelDomainList:
		return false // resolved IPs are applied via ipset, not here
	case SelProtocolPort:
		return strings.EqualFold(s.Protocol, proto) && portIn(s.Port, port)
	default:
		return false
	}
}

func cidrContains(cidr, ip string) bool {
	// lazy: prefix match if slash missing treat as exact
	if !strings.Contains(cidr, "/") {
		return cidr == ip
	}
	_, n, err := parseCIDR(cidr)
	if err != nil {
		return false
	}
	return n.contains(ip)
}

// minimal IPv4 CIDR without importing net in tests of logic... actually net is fine
func parseCIDR(cidr string) (string, *ipv4Net, error) {
	var a, b, c, d, bits int
	n, err := fmt.Sscanf(cidr, "%d.%d.%d.%d/%d", &a, &b, &c, &d, &bits)
	if err != nil || n != 5 || bits < 0 || bits > 32 {
		return "", nil, fmt.Errorf("bad cidr")
	}
	addr := uint32(a)<<24 | uint32(b)<<16 | uint32(c)<<8 | uint32(d)
	var mask uint32
	if bits == 0 {
		mask = 0
	} else {
		mask = ^uint32(0) << (32 - bits)
	}
	return cidr, &ipv4Net{addr: addr & mask, mask: mask}, nil
}

type ipv4Net struct{ addr, mask uint32 }

func (n *ipv4Net) contains(ip string) bool {
	var a, b, c, d int
	if _, err := fmt.Sscanf(ip, "%d.%d.%d.%d", &a, &b, &c, &d); err != nil {
		return false
	}
	addr := uint32(a)<<24 | uint32(b)<<16 | uint32(c)<<8 | uint32(d)
	return addr&n.mask == n.addr
}

func portIn(spec, port string) bool {
	if strings.Contains(spec, "-") {
		var a, b int
		if _, err := fmt.Sscanf(spec, "%d-%d", &a, &b); err != nil {
			return false
		}
		var p int
		if _, err := fmt.Sscanf(port, "%d", &p); err != nil {
			return false
		}
		return p >= a && p <= b
	}
	return spec == port
}
