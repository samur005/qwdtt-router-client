package keenetic

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	SetVPN      = "QWDTT_DOM_VPN"
	SetDirect   = "QWDTT_DOM_DIRECT"
	SetEndpoint = "QWDTT_ENDPOINT"
	SetSrcVPN   = "QWDTT_SRC_VPN"
	maxFallback = 64
)

// IPSetSync talks to the ipset binary. If the tool or kernel module is missing,
// Available returns false and the caller should use the in-process fallback.
type IPSetSync struct {
	Runner Runner
}

func (s IPSetSync) Available(ctx context.Context) bool {
	if s.Runner == nil {
		return false
	}
	_, _, err := s.Runner.Run(ctx, "ipset", "list", "-n")
	return err == nil
}

func (s IPSetSync) ensure(ctx context.Context, set string) error {
	if !strings.HasPrefix(set, ChainPrefix) {
		return fmt.Errorf("refusing to touch non-QWDTT ipset %q", set)
	}
	_, _, err := s.Runner.Run(ctx, "ipset", "create", set, "hash:ip", "timeout", "3600", "-exist")
	return err
}

func (s IPSetSync) Replace(ctx context.Context, set string, ips []string, timeout time.Duration) error {
	if err := s.ensure(ctx, set); err != nil {
		return err
	}
	tmp := set + "_TMP"
	_ = s.Destroy(ctx, tmp)
	sec := int(timeout.Seconds())
	if sec <= 0 {
		sec = 3600
	}
	if _, stderr, err := s.Runner.Run(ctx, "ipset", "create", tmp, "hash:ip", "timeout", fmt.Sprintf("%d", sec), "-exist"); err != nil {
		return fmt.Errorf("ipset create %s: %v %s", tmp, err, stderr)
	}
	for _, ip := range ips {
		_, _, _ = s.Runner.Run(ctx, "ipset", "add", tmp, ip, "timeout", fmt.Sprintf("%d", sec), "-exist")
	}
	if _, stderr, err := s.Runner.Run(ctx, "ipset", "swap", tmp, set); err != nil {
		_ = s.Destroy(ctx, tmp)
		return fmt.Errorf("ipset swap: %v %s", err, stderr)
	}
	return s.Destroy(ctx, tmp)
}

func (s IPSetSync) Destroy(ctx context.Context, set string) error {
	if !strings.HasPrefix(set, ChainPrefix) {
		return fmt.Errorf("refusing to destroy non-QWDTT ipset %q", set)
	}
	_, _, err := s.Runner.Run(ctx, "ipset", "destroy", set)
	return err
}

// RollbackIPSets removes only QWDTT_* sets.
func RollbackIPSets(ctx context.Context, r Runner) {
	if r == nil {
		return
	}
	for _, set := range []string{SetVPN, SetDirect, SetEndpoint, SetSrcVPN, SetVPN + "_TMP", SetDirect + "_TMP"} {
		_, _, _ = r.Run(ctx, "ipset", "destroy", set)
	}
}
