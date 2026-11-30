package devices

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/platform/keenetic"
)

var DefaultLeaseFiles = []string{
	"/tmp/dhcp.leases",
	"/var/lib/misc/dnsmasq.leases",
	"/opt/var/lib/misc/dnsmasq.leases",
	"/tmp/dnsmasq.leases",
}

type Store interface {
	Load(rel string, v any) error
	Save(rel string, v any, secret bool) error
	Exists(rel string) bool
}

type Manager struct {
	mu         sync.Mutex
	store      Store
	runner     keenetic.Runner
	ifaces     []string
	leaseFiles []string
	arpPath    string
	list       []Device
}

func NewManager(st Store, r keenetic.Runner, lan []string) *Manager {
	if len(lan) == 0 {
		lan = []string{"br0", "br1"}
	}
	m := &Manager{store: st, runner: r, ifaces: lan, leaseFiles: DefaultLeaseFiles, arpPath: "/proc/net/arp"}
	if st != nil && st.Exists("devices.json") {
		var list []Device
		if err := st.Load("devices.json", &list); err == nil {
			m.list = list
		}
	}
	return m
}

func (m *Manager) SetPaths(arp string, leases []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if arp != "" {
		m.arpPath = arp
	}
	if leases != nil {
		m.leaseFiles = leases
	}
}

func (m *Manager) List() []Device {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Device(nil), m.list...)
}

func (m *Manager) saveLocked() error {
	if m.store == nil {
		return nil
	}
	return m.store.Save("devices.json", m.list, false)
}

func (m *Manager) Scan(ctx context.Context) ([]Device, error) {
	m.mu.Lock()
	ifaces := map[string]bool{}
	for _, i := range m.ifaces {
		ifaces[i] = true
	}
	arpPath := m.arpPath
	leaseFiles := append([]string(nil), m.leaseFiles...)
	runner := m.runner
	existing := append([]Device(nil), m.list...)
	m.mu.Unlock()

	var discovered []Device
	if b, err := os.ReadFile(arpPath); err == nil {
		discovered = append(discovered, ParseARP(string(b), ifaces)...)
	}
	if runner != nil {
		out, _, err := runner.Run(ctx, "ip", "neigh", "show")
		if err == nil {
			discovered = append(discovered, ParseNeigh(out, ifaces)...)
		}
	}
	for _, f := range leaseFiles {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		discovered = append(discovered, ParseDnsmasqLeases(string(b))...)
	}

	now := time.Now().UTC()
	merged := MergeDevices(existing, discovered, now)
	for i := range merged {
		if merged[i].ID == "" {
			merged[i].ID = FormatDeviceID(merged[i])
		}
		if merged[i].Name == "" {
			if merged[i].Hostname != "" {
				merged[i].Name = merged[i].Hostname
			} else if merged[i].MAC != "" {
				merged[i].Name = merged[i].MAC
			}
		}
		if merged[i].Policy == "" {
			merged[i].Policy = "default"
		}
	}

	m.mu.Lock()
	m.list = merged
	err := m.saveLocked()
	out := append([]Device(nil), m.list...)
	m.mu.Unlock()
	return out, err
}

func (m *Manager) Get(id string) (Device, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.list {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

func (m *Manager) AddManual(d Device) (Device, error) {
	if d.MAC == "" && len(d.IPv4) == 0 {
		return Device{}, fmt.Errorf("mac or ipv4 is required")
	}
	if d.MAC != "" {
		d.MAC = CanonicalMAC(d.MAC)
		if !ValidMAC(d.MAC) {
			return Device{}, fmt.Errorf("invalid mac")
		}
	}
	d.Manual = true
	d.Source = "manual"
	d.LastSeen = time.Now().UTC()
	if d.Policy == "" {
		d.Policy = "default"
	}
	if d.ID == "" {
		d.ID = FormatDeviceID(d)
	}
	if d.Name == "" {
		d.Name = d.Hostname
		if d.Name == "" {
			d.Name = d.MAC
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.list {
		if x.ID == d.ID || (d.MAC != "" && x.MAC == d.MAC) {
			return Device{}, fmt.Errorf("device already exists")
		}
	}
	m.list = append(m.list, d)
	return d, m.saveLocked()
}

func (m *Manager) Patch(id string, name, comment, policy, iface string, ipv4 []string) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, d := range m.list {
		if d.ID != id {
			continue
		}
		if name != "" {
			d.Name = name
		}
		if comment != "" || comment == "" && name != "" {
			// comment can be set explicitly including empty if provided via pointer; keep simple overwrite when passed
		}
		if comment != "\x00" {
			// handled by caller
		}
		if iface != "" {
			d.Interface = iface
		}
		if policy != "" {
			switch policy {
			case "vpn", "direct", "default":
				d.Policy = policy
			default:
				return Device{}, fmt.Errorf("policy must be vpn, direct or default")
			}
		}
		if ipv4 != nil {
			d.IPv4 = ipv4
		}
		d.LastSeen = time.Now().UTC()
		m.list[i] = d
		return d, m.saveLocked()
	}
	return Device{}, fmt.Errorf("not found")
}

func (m *Manager) SetComment(id, comment string) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, d := range m.list {
		if d.ID == id {
			d.Comment = comment
			m.list[i] = d
			return d, m.saveLocked()
		}
	}
	return Device{}, fmt.Errorf("not found")
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Device
	found := false
	for _, d := range m.list {
		if d.ID == id {
			found = true
			continue
		}
		out = append(out, d)
	}
	if !found {
		return fmt.Errorf("not found")
	}
	m.list = out
	return m.saveLocked()
}

func (m *Manager) Filter(iface, source string) []Device {
	var out []Device
	for _, d := range m.List() {
		if iface != "" && d.Interface != iface {
			continue
		}
		if source != "" && d.Source != source {
			continue
		}
		out = append(out, d)
	}
	return out
}

func AllowedLAN(name string) bool {
	n := strings.ToLower(name)
	return n == "br0" || n == "br1"
}

type Update struct {
	Name      *string
	Comment   *string
	Policy    *string
	Interface *string
	IPv4      []string
}

func (m *Manager) Update(id string, u Update) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, d := range m.list {
		if d.ID != id {
			continue
		}
		if u.Name != nil {
			d.Name = *u.Name
		}
		if u.Comment != nil {
			d.Comment = *u.Comment
		}
		if u.Interface != nil {
			d.Interface = *u.Interface
		}
		if u.Policy != nil {
			switch *u.Policy {
			case "vpn", "direct", "default":
				d.Policy = *u.Policy
			default:
				return Device{}, fmt.Errorf("policy must be vpn, direct or default")
			}
		}
		if u.IPv4 != nil {
			d.IPv4 = u.IPv4
		}
		m.list[i] = d
		return d, m.saveLocked()
	}
	return Device{}, fmt.Errorf("not found")
}
