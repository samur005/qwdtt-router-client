package servers

import (
	"time"

	"github.com/samur005/qwdtt-router-client/internal/profiles"
)

// Server is a reachable qWDTT endpoint belonging to a profile.
type Server struct {
	ID         string    `json:"id"`
	ProfileID  string    `json:"profileId"`
	Name       string    `json:"name"`
	Host       string    `json:"host"`
	DTLSPort   int       `json:"dtlsPort"`
	WGPort     int       `json:"wgPort,omitempty"`
	ListenPort int       `json:"listenPort,omitempty"`
	Password   string    `json:"password,omitempty"`
	Hashes     []string  `json:"hashes,omitempty"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`

	// Probe results are only set after a real check; they are never invented.
	Reachable     *bool      `json:"reachable"`
	LatencyMS     *int64     `json:"latencyMs"`
	LastCheckAt   *time.Time `json:"lastCheckAt"`
	LastCheckErr  string     `json:"lastCheckError,omitempty"`
	ResolvedAddrs []string   `json:"resolvedAddrs,omitempty"`
	ProbeMethod   string     `json:"probeMethod,omitempty"`
}

func (s Server) Public() map[string]any {
	m := map[string]any{
		"id":            s.ID,
		"profileId":     s.ProfileID,
		"name":          s.Name,
		"host":          s.Host,
		"dtlsPort":      s.DTLSPort,
		"wgPort":        s.WGPort,
		"listenPort":    s.ListenPort,
		"password":      profiles.MaskString(s.Password),
		"hashes":        profiles.MaskList(s.Hashes),
		"active":        s.Active,
		"reachable":     s.Reachable,
		"latencyMs":     s.LatencyMS,
		"lastCheckAt":   s.LastCheckAt,
		"lastCheckError": s.LastCheckErr,
		"resolvedAddrs": s.ResolvedAddrs,
		"probeMethod":   s.ProbeMethod,
		"createdAt":     s.CreatedAt.UTC().Format(time.RFC3339),
		"updatedAt":     s.UpdatedAt.UTC().Format(time.RFC3339),
	}
	return m
}

func FromProfile(p profiles.Profile) Server {
	name := p.Name
	if name == "" {
		name = p.Host
	}
	return Server{
		ID: "srv-" + p.ID, ProfileID: p.ID, Name: name, Host: p.Host,
		DTLSPort: p.DTLSPort, WGPort: p.WGPort, ListenPort: p.ListenPort,
		Password: p.Password, Hashes: append([]string(nil), p.Hashes...),
		Active: p.Active, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func (s Server) Validate() error {
	p := profiles.Profile{Name: s.Name, Host: s.Host, Password: s.Password, Hashes: s.Hashes, DTLSPort: s.DTLSPort, Workers: 9}
	return p.Validate()
}
