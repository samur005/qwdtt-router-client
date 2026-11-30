package profiles

import "time"

func FromLink(p ParsedLink, id string) Profile {
	now := time.Now().UTC()
	mode := "raw"
	return Profile{
		ID: id, Name: p.Name, Host: p.Host, DTLSPort: p.DTLSPort, WGPort: p.WGPort,
		ListenPort: p.ListenPort, Password: p.Password, Hashes: append([]string(nil), p.Hashes...),
		Workers: p.Workers, Mode: mode, Source: p.Format, Format: p.Format,
		CreatedAt: now, UpdatedAt: now,
	}
}
