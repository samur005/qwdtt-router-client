package profiles

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ParsedLink is the normalized result of a confirmed share-link format.
type ParsedLink struct {
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	DTLSPort   int      `json:"dtlsPort"`
	WGPort     int      `json:"wgPort"`
	ListenPort int      `json:"listenPort"`
	Password   string   `json:"password"`
	Hashes     []string `json:"hashes"`
	Workers    int      `json:"workers"`
	Format     string   `json:"format"`
	Warnings   []string `json:"warnings,omitempty"`
	RawPeer    string   `json:"peer"`
}

const DefaultWorkers = 9
const LinkAdminPort = 56002

// ParseLink accepts only the formats documented in docs/RESEARCH.md.
func ParseLink(raw string) (ParsedLink, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, string(rune(0xFEFF))))
	if raw == "" {
		return ParsedLink{}, fmt.Errorf("empty link")
	}
	lower := strings.ToLower(raw)

	if (strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")) && strings.Contains(lower, "/call/join/") {
		return ParsedLink{}, fmt.Errorf("a VK call link carries a hash, not a server")
	}

	switch {
	case strings.HasPrefix(lower, "qwdtt://") || strings.HasPrefix(lower, "qwdtt:"):
		return parseQwdtt(raw)
	case strings.HasPrefix(lower, "wdtt://"):
		return parseWdtt(raw)
	default:
		if p, err := parseProfileJSON(raw); err == nil {
			return p, nil
		}
		return ParsedLink{}, fmt.Errorf("unsupported_format: not a wdtt://, qwdtt://config or profile JSON link")
	}
}

func parseQwdtt(raw string) (ParsedLink, error) {
	_, query, ok := strings.Cut(raw, "?")
	if !ok {
		return ParsedLink{}, fmt.Errorf("qwdtt link must be qwdtt://config?...")
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return ParsedLink{}, fmt.Errorf("unreadable qwdtt link: %w", err)
	}
	peer := strings.TrimSpace(q.Get("peer"))
	if peer == "" {
		return ParsedLink{}, fmt.Errorf("parameter peer is required")
	}
	password := first(q.Get("pass"), q.Get("password"))
	if strings.TrimSpace(password) == "" {
		return ParsedLink{}, fmt.Errorf("parameter pass is required")
	}
	hashes := parseHashList(first(q.Get("hashes"), q.Get("vk"), q.Get("vkHashes"), q.Get("hash")))
	name := q.Get("name")
	if name == "" {
		name = "Server"
	}
	workers := DefaultWorkers
	if w := q.Get("workers"); w != "" {
		n, err := strconv.Atoi(w)
		if err != nil {
			return ParsedLink{}, fmt.Errorf("workers must be a number")
		}
		if err := ValidateWorkers(n, true); err != nil {
			return ParsedLink{}, err
		}
		workers = n
	}
	host, port := splitPeer(peer)
	if p := first(q.Get("dtls_port"), q.Get("server_port")); p != "" && port == 0 {
		port, _ = strconv.Atoi(p)
	}
	listen := 0
	if lp := first(q.Get("port"), q.Get("listenPort")); lp != "" {
		listen, _ = strconv.Atoi(lp)
	}
	if listen == 0 {
		listen = 9000
	}
	if host == "" || port == 0 {
		return ParsedLink{}, fmt.Errorf("peer must include host and port")
	}
	out := ParsedLink{
		Name: name, Host: host, DTLSPort: port, ListenPort: listen,
		Password: password, Hashes: hashes, Workers: workers,
		Format: "qwdtt-config", RawPeer: net.JoinHostPort(host, strconv.Itoa(port)),
	}
	if port == LinkAdminPort {
		out.Warnings = append(out.Warnings, "admin_port")
	}
	return out, nil
}

func parseWdtt(raw string) (ParsedLink, error) {
	body := raw[len("wdtt://"):]
	name := "Server"
	body, frag, found := strings.Cut(body, "#")
	if found && strings.TrimSpace(frag) != "" {
		name = strings.TrimSpace(frag)
	}
	// Base64 JSON form used by ildarmaga/wdtt sharelink.
	if !strings.Contains(body, ":") || strings.Contains(body, "=") || looksBase64JSON(body) {
		if p, err := parseWdttBase64JSON(body, name); err == nil {
			return p, nil
		}
	}
	// Colon form: host:dtls:wg:listen:password[:hashes]
	parts := strings.Split(body, ":")
	if len(parts) < 5 {
		return ParsedLink{}, fmt.Errorf("unreadable wdtt link: expected host:dtls:wg:listen:password[:hashes]")
	}
	host := parts[0]
	dtls, err1 := atoiPort(parts[1])
	wg, err2 := atoiPort(parts[2])
	listen, err3 := atoiPort(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || host == "" {
		return ParsedLink{}, fmt.Errorf("wdtt link has an invalid port or host")
	}
	password := parts[4]
	var hashes []string
	if len(parts) > 5 {
		hashes = parseHashList(strings.Join(parts[5:], ":"))
	}
	if password == "" {
		return ParsedLink{}, fmt.Errorf("wdtt link carries no password")
	}
	out := ParsedLink{
		Name: name, Host: host, DTLSPort: dtls, WGPort: wg, ListenPort: listen,
		Password: password, Hashes: hashes, Workers: DefaultWorkers,
		Format: "wdtt-colon", RawPeer: net.JoinHostPort(host, strconv.Itoa(dtls)),
	}
	if dtls == LinkAdminPort {
		out.Warnings = append(out.Warnings, "admin_port")
	}
	return out, nil
}

func looksBase64JSON(s string) bool {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if data, err := enc.DecodeString(s); err == nil && len(data) > 0 && data[0] == '{' {
			return true
		}
	}
	return false
}

func parseWdttBase64JSON(body, name string) (ParsedLink, error) {
	var data []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		data, err = enc.DecodeString(body)
		if err == nil {
			break
		}
	}
	if err != nil {
		return ParsedLink{}, err
	}
	p, err := parseProfileJSONBytes(data)
	if err != nil {
		return ParsedLink{}, err
	}
	if p.Name == "Server" && name != "" {
		p.Name = name
	}
	p.Format = "wdtt-base64-json"
	return p, nil
}

func parseProfileJSON(raw string) (ParsedLink, error) {
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		return parseProfileJSONBytes([]byte(raw))
	}
	return parseWdttBase64JSON(raw, "")
}

func parseProfileJSONBytes(data []byte) (ParsedLink, error) {
	var legacy struct {
		Name     string      `json:"name"`
		Ps       string      `json:"ps"`
		IP       string      `json:"ip"`
		Add      string      `json:"add"`
		Peer     string      `json:"peer"`
		Dtls     int         `json:"dtls"`
		Raw      int         `json:"raw"`
		Pass     string      `json:"pass"`
		Password string      `json:"password"`
		Id       string      `json:"id"`
		Hash     string      `json:"hash"`
		Hashes   interface{} `json:"hashes"`
		VKHashes interface{} `json:"vkHashes"`
		Port     int         `json:"port"`
		Listen   int         `json:"listenPort"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return ParsedLink{}, fmt.Errorf("invalid JSON in link: %w", err)
	}
	pass := first(legacy.Password, legacy.Pass, legacy.Id)
	host := first(legacy.Peer, legacy.IP, legacy.Add)
	dtls := legacy.Dtls
	hostOnly, port := splitPeer(host)
	if port != 0 {
		host = hostOnly
		if dtls == 0 {
			dtls = port
		}
	} else {
		host = hostOnly
	}
	if host == "" || pass == "" {
		return ParsedLink{}, fmt.Errorf("profile JSON missing host or password")
	}
	if dtls == 0 {
		dtls = 56000
	}
	listen := legacy.Listen
	if listen == 0 {
		listen = legacy.Port
	}
	if listen == 0 {
		listen = 9000
	}
	name := first(legacy.Name, legacy.Ps)
	if name == "" {
		name = "Server"
	}
	hashes := parseHashAny(legacy.Hashes)
	if len(hashes) == 0 {
		hashes = parseHashAny(legacy.VKHashes)
	}
	if len(hashes) == 0 {
		hashes = parseHashList(legacy.Hash)
	}
	return ParsedLink{
		Name: name, Host: host, DTLSPort: dtls, ListenPort: listen,
		Password: pass, Hashes: hashes, Workers: DefaultWorkers,
		Format: "profile-json", RawPeer: net.JoinHostPort(host, strconv.Itoa(dtls)),
	}, nil
}

func ValidateWorkers(n int, strict bool) error {
	if n <= 0 {
		return fmt.Errorf("workers must be > 0")
	}
	if strict && n%DefaultWorkers != 0 {
		return fmt.Errorf("workers must be a multiple of %d", DefaultWorkers)
	}
	return nil
}

func parseHashList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		p = normalizeVKHash(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseHashAny(v interface{}) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		return parseHashList(t)
	case []interface{}:
		var parts []string
		for _, e := range t {
			if s, ok := e.(string); ok {
				parts = append(parts, s)
			}
		}
		return parseHashList(strings.Join(parts, ","))
	default:
		return nil
	}
}

func normalizeVKHash(value string) string {
	value = strings.TrimSpace(value)
	marker := "/call/join/"
	if index := strings.Index(strings.ToLower(value), marker); index >= 0 {
		value = value[index+len(marker):]
	}
	value = strings.Trim(value, "/")
	if index := strings.IndexAny(value, "/?#"); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

func splitPeer(peer string) (string, int) {
	peer = strings.TrimSpace(peer)
	host, p, err := net.SplitHostPort(peer)
	if err != nil {
		return strings.Trim(peer, "[]"), 0
	}
	n, _ := strconv.Atoi(p)
	return host, n
}

func first(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func atoiPort(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || n > 65535 {
		return 0, fmt.Errorf("invalid port")
	}
	return n, nil
}
