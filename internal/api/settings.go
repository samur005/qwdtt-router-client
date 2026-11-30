package api

import "github.com/samur005/qwdtt-router-client/internal/platform/keenetic"

type Settings struct {
	DefaultMode              string   `json:"defaultMode"`
	Autostart                bool     `json:"autostart"`
	KillSwitch               bool     `json:"killSwitch"`
	WANInterface             string   `json:"wanInterface"`
	LANInterfaces            []string `json:"lanInterfaces"`
	BindSecondaryLan         bool     `json:"bindSecondaryLan"`
	ListenPort               int      `json:"listenPort"`
	Bind                     string   `json:"bind,omitempty"`
	TunName                  string   `json:"tunName"`
	DeviceIDSuffix           string   `json:"deviceIdSuffix"`
	WorkersDefault           int      `json:"workersDefault"`
	WorkersStrictMultipleOf9 bool     `json:"workersStrictMultipleOf9"`
	SubscriptionOverride     string   `json:"subscriptionOverride"`
	DNSLeakProtect           bool     `json:"dnsLeakProtect"`
	SessionDays              int      `json:"sessionDays"`
	MinFreeOptMib            int      `json:"minFreeOptMib"`
	TablePool                []int    `json:"tablePool"`
	FwmarkPool               []string `json:"fwmarkPool"`
}

func DefaultSettings() Settings {
	marks := make([]string, 0, len(keenetic.MarkPool))
	for _, m := range keenetic.MarkPool {
		marks = append(marks, "0x"+itoaHex(m))
	}
	return Settings{
		DefaultMode:              "raw",
		WANInterface:             "eth3",
		LANInterfaces:            []string{"br0", "br1"},
		BindSecondaryLan:         true,
		ListenPort:               8787,
		Bind:                     "127.0.0.1:8787",
		TunName:                  keenetic.TUNName,
		DeviceIDSuffix:           "kn-1913",
		WorkersDefault:           9,
		WorkersStrictMultipleOf9: true,
		SubscriptionOverride:     "detach",
		DNSLeakProtect:           true,
		SessionDays:              7,
		MinFreeOptMib:            32,
		TablePool:                append([]int(nil), keenetic.TablePool...),
		FwmarkPool:               marks,
	}
}

func (s Settings) Public() map[string]any {
	return map[string]any{
		"defaultMode":              s.DefaultMode,
		"autostart":                s.Autostart,
		"killSwitch":               s.KillSwitch,
		"wanInterface":             s.WANInterface,
		"lanInterfaces":            s.LANInterfaces,
		"bindSecondaryLan":         s.BindSecondaryLan,
		"listenPort":               s.ListenPort,
		"bind":                     s.Bind,
		"tunName":                  s.TunName,
		"deviceIdSuffix":           s.DeviceIDSuffix,
		"workersDefault":           s.WorkersDefault,
		"workersStrictMultipleOf9": s.WorkersStrictMultipleOf9,
		"subscriptionOverride":     s.SubscriptionOverride,
		"dnsLeakProtect":           s.DNSLeakProtect,
		"sessionDays":              s.SessionDays,
		"minFreeOptMib":            s.MinFreeOptMib,
		"tablePool":                s.TablePool,
		"fwmarkPool":               s.FwmarkPool,
		"reservedForbidden": map[string]any{
			"fwmark":        []string{"0x3001", "0xffffa00", "0xffffaaa"},
			"tables":        keenetic.ForbiddenTables,
			"interfaces":    []string{"t2s1"},
			"chainPrefixes": []string{"_NDM_"},
			"chains":        []string{"HRNEO_CONNMARK"},
		},
	}
}

func itoaHex(v uint32) string {
	const hexdigits = "0123456789abcdef"
	if v == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = hexdigits[v&0xf]
		v >>= 4
	}
	return string(buf[i:])
}
