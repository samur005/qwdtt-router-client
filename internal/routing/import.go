package routing

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// ParseListText accepts a user-supplied whitelist/blacklist:
// one domain or CIDR per line, optional comments starting with #.
// A first line of the form "action: vpn" or "action: direct" sets the default.
func ParseListText(raw, defaultAction string) (cidrs, domains []string, action Action, err error) {
	action = Action(strings.ToLower(strings.TrimSpace(defaultAction)))
	if action == "" {
		action = ActionDirect
	}
	if action != ActionDirect && action != ActionVPN {
		return nil, nil, "", fmt.Errorf("action must be vpn or direct")
	}
	sc := bufio.NewScanner(strings.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
			if line == "" {
				continue
			}
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "action:") {
			a := Action(strings.TrimSpace(low[len("action:"):]))
			if a != ActionDirect && a != ActionVPN {
				return nil, nil, "", fmt.Errorf("line %d: action must be vpn or direct", lineNo)
			}
			action = a
			continue
		}
		// hosts-file: "0.0.0.0 domain" or "127.0.0.1 domain"
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "0.0.0.0" || fields[0] == "127.0.0.1" || fields[0] == "::") {
			line = fields[1]
		} else {
			line = fields[0]
		}
		line = strings.TrimPrefix(strings.ToLower(line), "*.")
		line = strings.TrimPrefix(line, ".")
		line = strings.TrimSuffix(line, ".")
		if isCIDR(line) {
			cidrs = append(cidrs, line)
			continue
		}
		if ip := net.ParseIP(line); ip != nil && ip.To4() != nil {
			cidrs = append(cidrs, line+"/32")
			continue
		}
		if isDomain(line) {
			domains = append(domains, line)
			continue
		}
		return nil, nil, "", fmt.Errorf("line %d: not a domain or CIDR: %q", lineNo, line)
	}
	if err := sc.Err(); err != nil {
		return nil, nil, "", err
	}
	cidrs = uniqueSorted(cidrs)
	domains = uniqueSorted(domains)
	if len(cidrs) == 0 && len(domains) == 0 {
		return nil, nil, "", fmt.Errorf("list is empty")
	}
	return cidrs, domains, action, nil
}

func isCIDR(s string) bool {
	_, n, err := net.ParseCIDR(s)
	return err == nil && n != nil
}

func isDomain(s string) bool {
	if s == "" || strings.ContainsAny(s, " /\\") || !strings.Contains(s, ".") {
		return false
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			// allow IDN in unicode form
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// FetchList downloads a plain-text list (domains/CIDR) from a URL.
func FetchList(client *http.Client, rawURL string) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "qWDTT-Router/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("list HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}
