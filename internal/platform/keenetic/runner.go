package keenetic

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Runner is a testable wrapper around ip/iptables/ipset (and similar) commands.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout string, stderr string, err error)
}

type ExecRunner struct {
	Timeout time.Duration
}

func (r ExecRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	to := r.Timeout
	if to == 0 {
		to = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	return out.String(), errb.String(), err
}

// ScriptedRunner is used in unit tests.
type ScriptedRunner struct {
	// Responses keyed by "name arg1 arg2..."
	Responses map[string]CmdResult
	Calls     [][]string
	// If a command is missing from Responses, FailMissing controls the error.
	FailMissing bool
}

type CmdResult struct {
	Stdout string
	Stderr string
	Err    error
}

func (s *ScriptedRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	line := append([]string{name}, args...)
	s.Calls = append(s.Calls, line)
	key := strings.Join(line, " ")
	if r, ok := s.Responses[key]; ok {
		return r.Stdout, r.Stderr, r.Err
	}
	// prefix match on first tokens for iptables -S dumps etc
	for k, r := range s.Responses {
		if strings.HasPrefix(key, k) {
			return r.Stdout, r.Stderr, r.Err
		}
	}
	if s.FailMissing {
		return "", "not scripted: " + key, fmt.Errorf("not scripted: %s", key)
	}
	return "", "", nil
}

func (s *ScriptedRunner) CalledContaining(parts ...string) bool {
	for _, c := range s.Calls {
		joined := strings.Join(c, " ")
		ok := true
		for _, p := range parts {
			if !strings.Contains(joined, p) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
