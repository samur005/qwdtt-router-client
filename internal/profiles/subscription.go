package profiles

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// SubscriptionUserAgent is the UA used by the official qWDTT app and this client.
const SubscriptionUserAgent = "qWDTT-Subscription/1.0"

type SubscriptionJSON struct {
	SubscriptionName string              `json:"subscriptionName"`
	GroupName        string              `json:"groupName"`
	Description      string              `json:"description,omitempty"`
	TrafficUsedMb    float64             `json:"trafficUsedMb,omitempty"`
	TrafficLimitMb   float64             `json:"trafficLimitMb,omitempty"`
	UpdatedAt        string              `json:"updatedAt,omitempty"`
	Version          int                 `json:"version,omitempty"`
	Profiles         []SubscriptionEntry `json:"profiles,omitempty"`
	Servers          []SubscriptionEntry `json:"servers,omitempty"`
}

type SubscriptionEntry struct {
	Name           string `json:"name"`
	Peer           string `json:"peer"`
	Hashes         string `json:"hashes,omitempty"`
	VKHashes       string `json:"vkHashes,omitempty"`
	WorkersPerHash int    `json:"workersPerHash,omitempty"`
	Workers        int    `json:"workers,omitempty"`
	Port           int    `json:"port,omitempty"`
	ListenPort     int    `json:"listenPort,omitempty"`
	Password       string `json:"password,omitempty"`
	Pass           string `json:"pass,omitempty"`
}

func ParseSubscriptionBody(body []byte) (SubscriptionJSON, error) {
	body = bytesTrim(body)
	var raw []byte
	if len(body) > 0 && body[0] != '{' {
		var err error
		raw, err = decodeBase64(string(body))
		if err != nil {
			return SubscriptionJSON{}, fmt.Errorf("unsupported_format: expected JSON or base64 JSON")
		}
	} else {
		raw = body
	}
	var sub SubscriptionJSON
	if err := json.Unmarshal(raw, &sub); err != nil {
		return SubscriptionJSON{}, fmt.Errorf("unsupported_format: %w", err)
	}
	entries := sub.Profiles
	if len(entries) == 0 {
		entries = sub.Servers
	}
	if len(entries) == 0 {
		return SubscriptionJSON{}, fmt.Errorf("subscription has no profiles")
	}
	sub.Profiles = entries
	return sub, nil
}

func EntriesToLinks(sub SubscriptionJSON) ([]ParsedLink, error) {
	var out []ParsedLink
	for i, e := range sub.Profiles {
		if strings.TrimSpace(e.Peer) == "" {
			return nil, fmt.Errorf("profile %d: peer is required", i)
		}
		pass := first(e.Password, e.Pass)
		if pass == "" {
			return nil, fmt.Errorf("profile %q: password is required", e.Name)
		}
		hashes := parseHashList(first(e.Hashes, e.VKHashes))
		if len(hashes) == 0 {
			return nil, fmt.Errorf("profile %q: hashes is required", e.Name)
		}
		host, port := splitPeer(e.Peer)
		if host == "" {
			return nil, fmt.Errorf("profile %q: invalid peer", e.Name)
		}
		if port == 0 {
			port = 56000
		}
		workers := e.Workers
		if workers <= 0 && e.WorkersPerHash > 0 {
			workers = e.WorkersPerHash * len(hashes)
		}
		if workers <= 0 {
			workers = DefaultWorkers
		}
		listen := e.ListenPort
		if listen <= 0 {
			listen = e.Port
		}
		if listen <= 0 {
			listen = 9000
		}
		name := e.Name
		if name == "" {
			name = sub.SubscriptionName
			if name == "" {
				name = "Server"
			}
		}
		out = append(out, ParsedLink{
			Name: name, Host: host, DTLSPort: port, ListenPort: listen,
			Password: pass, Hashes: hashes, Workers: workers,
			Format: "subscription-json", RawPeer: net.JoinHostPort(host, strconv.Itoa(port)),
		})
	}
	return out, nil
}

func FetchSubscription(client *http.Client, rawURL string) (SubscriptionJSON, []byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return SubscriptionJSON{}, nil, err
	}
	req.Header.Set("User-Agent", SubscriptionUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return SubscriptionJSON{}, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return SubscriptionJSON{}, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SubscriptionJSON{}, body, fmt.Errorf("subscription HTTP %d", resp.StatusCode)
	}
	sub, err := ParseSubscriptionBody(body)
	return sub, body, err
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if data, err := enc.DecodeString(s); err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("not base64")
}

func bytesTrim(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}
