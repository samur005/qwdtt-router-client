package keenetic

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestApplyAndRollbackOnlyOwnRules(t *testing.T) {
	r := &ScriptedRunner{Responses: map[string]CmdResult{
		"ip rule show": {Stdout: "32766: from all lookup main\n"},
	}}
	b := NewBackend(r)
	slot, err := b.EnsureApply(context.Background(), Policy{
		TUN:           "qwdtt0",
		TUNAddr:       "10.7.0.2/32",
		EndpointHosts: []string{"203.0.113.10:56000"},
		MTU:           1280,
	})
	if err != nil {
		t.Fatal(err)
	}
	if slot.Table != PreferredTable || slot.Mark != PreferredMark {
		t.Fatalf("%+v", slot)
	}
	// must not flush globally or touch main default
	for _, c := range r.Calls {
		joined := strings.Join(c, " ")
		if joined == "iptables -F" || strings.HasSuffix(joined, "iptables -t mangle -F") || joined == "iptables -t filter -F" {
			t.Fatalf("global flush: %s", joined)
		}
		if strings.Contains(joined, "ip route") && strings.Contains(joined, "default") && !strings.Contains(joined, "table ") {
			t.Fatalf("main default changed: %s", joined)
		}
		if strings.Contains(joined, "0x3001") || strings.Contains(joined, " lookup 301") {
			t.Fatalf("reserved resource: %s", joined)
		}
	}
	if !r.CalledContaining("iptables", "-N", "QWDTT_MARK") {
		t.Fatal("missing QWDTT_MARK")
	}
	if !r.CalledContaining("iptables", "QWDTT_BYPASS", "-d", "203.0.113.10") {
		t.Fatal("missing endpoint bypass")
	}
	if !r.CalledContaining("ip", "route", "replace", "default", "dev", "qwdtt0", "table", "25180") {
		t.Fatal("missing policy default")
	}

	if err := b.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !r.CalledContaining("iptables", "-F", "QWDTT_MARK") {
		t.Fatal("rollback must flush own chain")
	}
	if !r.CalledContaining("ip", "rule", "del", "pref", "25100") {
		t.Fatal("rollback must drop own ip rule")
	}
}

func TestRefuseForbiddenSlot(t *testing.T) {
	r := &ScriptedRunner{Responses: map[string]CmdResult{"ip rule show": {}}}
	b := NewBackend(r)
	_, err := b.EnsureApply(context.Background(), Policy{Slot: Slot{Table: 301, Mark: 0x5144}})
	if err == nil || !strings.Contains(err.Error(), "slot_conflict") {
		t.Fatalf("err=%v", err)
	}
}

func TestRollbackOnApplyFailure(t *testing.T) {
	r := &ScriptedRunner{Responses: map[string]CmdResult{
		"ip rule show": {Stdout: ""},
	}}
	// fail when installing the policy default
	r.Responses["ip route replace default dev qwdtt0 table 25180"] = CmdResult{Err: fmt.Errorf("boom")}
	b := NewBackend(r)
	_, err := b.EnsureApply(context.Background(), Policy{TUN: "qwdtt0", EndpointHosts: []string{"1.2.3.4"}})
	if err == nil {
		t.Fatal("expected error")
	}
	if !r.CalledContaining("iptables", "-X", "QWDTT_MARK") && !r.CalledContaining("iptables", "-F", "QWDTT_MARK") {
		t.Fatal("expected rollback after failure")
	}
}

func TestRefuseGlobalFlushAndMainDefault(t *testing.T) {
	b := NewBackend(&ScriptedRunner{})
	if err := b.run(context.Background(), "iptables", "-F"); err == nil {
		t.Fatal("must refuse global -F")
	}
	if err := b.run(context.Background(), "ip", "route", "replace", "default", "via", "1.2.3.4"); err == nil {
		t.Fatal("must refuse main default")
	}
	// flushing our own chain is allowed
	if err := b.run(context.Background(), "iptables", "-t", "mangle", "-F", "QWDTT_MARK"); err != nil {
		t.Fatal(err)
	}
}

func TestOccupiedPreferredFallsBack(t *testing.T) {
	r := &ScriptedRunner{Responses: map[string]CmdResult{
		"ip rule show": {Stdout: "25100: from all fwmark 0x5144 lookup 25180\n"},
	}}
	b := NewBackend(r)
	slot, err := b.EnsureApply(context.Background(), Policy{TUN: "qwdtt0"})
	if err != nil {
		t.Fatal(err)
	}
	if slot.Table != 25181 || slot.Mark != 0x5145 {
		t.Fatalf("%+v", slot)
	}
}
