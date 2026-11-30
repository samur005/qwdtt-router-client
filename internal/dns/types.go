package dns

import (
	"time"
)

const (
	DoHWarning = "Доменные правила не действуют для устройств с DoH/DoT или DNS мимо роутера."

	SetVPN     = "QWDTT_DOM_VPN"
	SetDirect  = "QWDTT_DOM_DIRECT"
	SetEndpoint = "QWDTT_ENDPOINT"
	SetSrcVPN  = "QWDTT_SRC_VPN"

	MinRefresh = 30 * time.Second
	MaxTTL     = time.Hour
)

type Config struct {
	LeakProtect      bool   `json:"leakProtect"`
	VPNResolver      string `json:"vpnResolver"` // tunnel | system | explicit
	VPNResolverAddr  string `json:"vpnResolverAddr,omitempty"`
	DirectResolver   string `json:"directResolver"` // system | explicit
	DirectResolverAddr string `json:"directResolverAddr,omitempty"`
	ForwarderPort    int    `json:"forwarderPort"`
	Lists            []List `json:"lists,omitempty"`
}

func DefaultConfig() Config {
	return Config{
		LeakProtect:    true,
		VPNResolver:    "tunnel",
		DirectResolver: "system",
	}
}

func (c Config) Warnings() []string {
	return []string{DoHWarning}
}

type List struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Action    string    `json:"action,omitempty"` // vpn | direct (default vpn)
	Domains   []string  `json:"domains"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Record struct {
	Name   string        `json:"name"`
	Type   string        `json:"type"` // A or CNAME
	IP     string        `json:"ip,omitempty"`
	CNAME  string        `json:"cname,omitempty"`
	TTL    time.Duration `json:"ttl"`
	Source string        `json:"source"`
}

type Resolved struct {
	Domain    string    `json:"domain"`
	ListID    string    `json:"listId,omitempty"`
	IPs       []string  `json:"ips"`
	Records   []Record  `json:"records"`
	TTL       int       `json:"ttlSeconds"`
	ExpiresAt time.Time `json:"expiresAt"`
	Set       string    `json:"set,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Status struct {
	Config
	Warnings     []string   `json:"warnings"`
	IPSetAvailable bool     `json:"ipsetAvailable"`
	IPSetFallback  string   `json:"ipsetFallback,omitempty"`
	Resolved     []Resolved `json:"resolved,omitempty"`
}
