package profiles

import "time"

type Profile struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Host       string    `json:"host"`
	DTLSPort   int       `json:"dtlsPort"`
	WGPort     int       `json:"wgPort,omitempty"`
	ListenPort int       `json:"listenPort"`
	Password   string    `json:"password"`
	Hashes     []string  `json:"hashes"`
	Workers    int       `json:"workers"`
	Mode       string    `json:"mode,omitempty"`
	Active     bool      `json:"active,omitempty"`
	Source     string    `json:"source,omitempty"`
	Format     string    `json:"format,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (p Profile) Public() map[string]any {
	return map[string]any{
		"id":         p.ID,
		"name":       p.Name,
		"host":       p.Host,
		"dtlsPort":   p.DTLSPort,
		"wgPort":     p.WGPort,
		"listenPort": p.ListenPort,
		"password":   MaskString(p.Password),
		"hashes":     MaskList(p.Hashes),
		"workers":    p.Workers,
		"mode":       p.Mode,
		"active":     p.Active,
		"source":     p.Source,
		"format":     p.Format,
		"createdAt":  p.CreatedAt.UTC().Format(time.RFC3339),
		"updatedAt":  p.UpdatedAt.UTC().Format(time.RFC3339),
		"peer":       p.Peer(),
	}
}

func (p Profile) Peer() string {
	if p.Host == "" {
		return ""
	}
	port := p.DTLSPort
	if port == 0 {
		port = 56000
	}
	return fmtJoin(p.Host, port)
}

func (p Profile) Validate() error {
	if p.Name == "" {
		return errf("name is required")
	}
	if p.Host == "" {
		return errf("host is required")
	}
	if p.Password == "" {
		return errf("password is required")
	}
	if len(p.Hashes) == 0 {
		return errf("hashes is required")
	}
	if p.DTLSPort < 0 || p.DTLSPort > 65535 {
		return errf("dtlsPort is invalid")
	}
	if p.Workers == 0 {
		return nil
	}
	return ValidateWorkers(p.Workers, true)
}

type Subscription struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	AutoSync  bool      `json:"autoSync"`
	UpdatedAt time.Time `json:"updatedAt"`
	LastError string    `json:"lastError,omitempty"`
}

func (s Subscription) Public() map[string]any {
	return map[string]any{
		"id":        s.ID,
		"name":      s.Name,
		"url":       s.URL,
		"autoSync":  s.AutoSync,
		"updatedAt": s.UpdatedAt.UTC().Format(time.RFC3339),
		"lastError": s.LastError,
	}
}
