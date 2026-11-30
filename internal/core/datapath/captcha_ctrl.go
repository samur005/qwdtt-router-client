package datapath

import (
	"strings"
	"sync/atomic"
)

// CaptchaResultChan receives a captcha token from an external solver (Web UI / operator).
// There is no in-process fake solver: without a token the credential path waits or fails.
var CaptchaResultChan = make(chan string, 1)

var captchaModeValue atomic.Value

func init() {
	captchaModeValue.Store("auto")
}

func normalizeCaptchaMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "auto", "rjs", "wv":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "auto"
	}
}

func setCaptchaMode(mode string) string {
	normalized := normalizeCaptchaMode(mode)
	captchaModeValue.Store(normalized)
	return normalized
}

func getCaptchaMode() string {
	mode, _ := captchaModeValue.Load().(string)
	if mode == "" {
		return "auto"
	}
	return mode
}

func drainCaptchaResult() {
	select {
	case <-CaptchaResultChan:
	default:
	}
}
