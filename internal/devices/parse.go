package devices

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"time"
)

type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Hostname  string    `json:"hostname,omitempty"`
	MAC       string    `json:"mac,omitempty"`
	IPv4      []string  `json:"ipv4"`
	IPv6      []string  `json:"ipv6"`
	Interface string    `json:"interface,omitempty"`
	Source    string    `json:"source"` // manual | neigh | dhcp-observed
	LastSeen  time.Time `json:"lastSeen"`
	Comment   string    `json:"comment,omitempty"`
	Manual    bool      `json:"manual"`
	Policy    string    `json:"policy,omitempty"` // vpn | direct | default
}

func CanonicalMAC(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, "-", ":")
	if hw, err := net.ParseMAC(s); err == nil {
		return strings.ToLower(hw.String())
	}
	return s
}

func ValidMAC(s string) bool {
	_, err := net.ParseMAC(CanonicalMAC(s))
	return err == nil
}

// ParseARP parses /proc/net/arp.
func ParseARP(text string, ifaces map[string]bool) []Device {
	var out []Device
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "IP address") || strings.HasPrefix(line, "IP") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		ip, mac, dev := f[0], CanonicalMAC(f[3]), f[5]
		if mac == "00:00:00:00:00:00" || strings.EqualFold(mac, "00:00:00:00:00:00") {
			continue
		}
		if ifaces != nil && !ifaces[dev] {
			continue
		}
		if net.ParseIP(ip) == nil || !ValidMAC(mac) {
			continue
		}
		out = append(out, Device{
			MAC: mac, IPv4: []string{ip}, Interface: dev, Source: "neigh", LastSeen: time.Now().UTC(),
		})
	}
	return out
}

// ParseNeigh parses `ip neigh show` output.
func ParseNeigh(text string, ifaces map[string]bool) []Device {
	var out []Device
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 {
			continue
		}
		ip := f[0]
		var dev, mac, state string
		for i, tok := range f {
			if tok == "dev" && i+1 < len(f) {
				dev = f[i+1]
			}
			if tok == "lladdr" && i+1 < len(f) {
				mac = CanonicalMAC(f[i+1])
			}
		}
		if len(f) > 0 {
			state = f[len(f)-1]
		}
		if state == "FAILED" || state == "INCOMPLETE" || mac == "" || mac == "00:00:00:00:00:00" {
			continue
		}
		if ifaces != nil && dev != "" && !ifaces[dev] {
			continue
		}
		addr := net.ParseIP(ip)
		if addr == nil || !ValidMAC(mac) {
			continue
		}
		d := Device{MAC: mac, Interface: dev, Source: "neigh", LastSeen: time.Now().UTC()}
		if addr.To4() != nil {
			d.IPv4 = []string{ip}
		} else {
			d.IPv6 = []string{ip}
		}
		out = append(out, d)
	}
	return out
}

// ParseDnsmasqLeases parses "expiry mac ip hostname clientid" lines.
func ParseDnsmasqLeases(text string) []Device {
	var out []Device
	sc := bufio.NewScanner(strings.NewReader(text))
	now := time.Now().UTC()
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		mac := CanonicalMAC(f[1])
		ip := f[2]
		host := f[3]
		if host == "*" {
			host = ""
		}
		if !ValidMAC(mac) || net.ParseIP(ip) == nil {
			continue
		}
		d := Device{
			Name: host, Hostname: host, MAC: mac, Source: "dhcp-observed", LastSeen: now,
		}
		if net.ParseIP(ip).To4() != nil {
			d.IPv4 = []string{ip}
		} else {
			d.IPv6 = []string{ip}
		}
		out = append(out, d)
	}
	return out
}

// MergeDevices combines ARP/neigh/DHCP/manual records by MAC (preferred) or IPv4.
// Manual name/comment/policy are preserved.
func MergeDevices(existing, discovered []Device, now time.Time) []Device {
	index := map[string]int{}
	var out []Device
	keyOf := func(d Device) string {
		if d.MAC != "" {
			return "mac:" + d.MAC
		}
		if len(d.IPv4) > 0 {
			return "ip:" + d.IPv4[0]
		}
		return "id:" + d.ID
	}
	add := func(d Device) {
		k := keyOf(d)
		if i, ok := index[k]; ok {
			out[i] = mergeOne(out[i], d, now)
			return
		}
		index[k] = len(out)
		out = append(out, d)
	}
	for _, d := range existing {
		add(d)
	}
	for _, d := range discovered {
		add(d)
	}
	return out
}

func mergeOne(a, b Device, now time.Time) Device {
	if a.Manual {
		// keep manual identity; refresh addresses/iface/seen from discovery
		a.IPv4 = union(a.IPv4, b.IPv4)
		a.IPv6 = union(a.IPv6, b.IPv6)
		if a.Interface == "" {
			a.Interface = b.Interface
		}
		if a.Hostname == "" {
			a.Hostname = b.Hostname
		}
		if !b.LastSeen.IsZero() {
			a.LastSeen = b.LastSeen
		} else {
			a.LastSeen = now
		}
		return a
	}
	// prefer dhcp hostname if present
	if b.Hostname != "" && (a.Hostname == "" || b.Source == "dhcp-observed") {
		a.Hostname = b.Hostname
		if a.Name == "" || a.Name == a.MAC {
			a.Name = b.Hostname
		}
	}
	a.IPv4 = union(a.IPv4, b.IPv4)
	a.IPv6 = union(a.IPv6, b.IPv6)
	if b.Interface != "" {
		a.Interface = b.Interface
	}
	if b.Source == "dhcp-observed" || a.Source == "" {
		a.Source = b.Source
	}
	if !b.LastSeen.IsZero() {
		a.LastSeen = b.LastSeen
	} else {
		a.LastSeen = now
	}
	if a.MAC == "" {
		a.MAC = b.MAC
	}
	return a
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range append(append([]string{}, a...), b...) {
		if x == "" || seen[x] {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	return out
}

func FormatDeviceID(d Device) string {
	if d.MAC != "" {
		return "mac-" + strings.ReplaceAll(d.MAC, ":", "")
	}
	if len(d.IPv4) > 0 {
		return "ip-" + strings.ReplaceAll(d.IPv4[0], ".", "-")
	}
	return fmt.Sprintf("dev-%d", time.Now().UnixNano())
}
