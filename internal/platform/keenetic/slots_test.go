package keenetic

import (
	"context"
	"strings"
	"testing"
)

func TestParseAndAllocate(t *testing.T) {
	occ := ParseIPRules(`
0:	from all lookup local
32766:	from all lookup main
32767:	from all lookup default
25100:	from all fwmark 0x3001 lookup 301
`)
	if !IsForbiddenMark(0x3001) || !IsForbiddenTable(301) {
		t.Fatal("forbidden lists")
	}
	if _, ok := occ.Marks[0x3001]; !ok {
		t.Fatalf("mark not parsed: %+v", occ)
	}
	if _, ok := occ.Tables[301]; !ok {
		t.Fatalf("table not parsed: %+v", occ)
	}
	slot, err := AllocateSlot(occ)
	if err != nil {
		t.Fatal(err)
	}
	if slot.Table != PreferredTable || slot.Mark != PreferredMark {
		t.Fatalf("preferred slot not chosen: %+v", slot)
	}
	if err := RejectIfForbiddenRequested(301, 0x5144); err == nil {
		t.Fatal("must reject table 301")
	}
	if err := RejectIfForbiddenRequested(25180, 0xffffaaa); err == nil {
		t.Fatal("must reject mark")
	}
}

func TestFallbackWhenPreferredBusy(t *testing.T) {
	occ := Occupancy{Marks: map[uint32]string{0x5144: "busy"}, Tables: map[int]string{25180: "busy"}}
	slot, err := AllocateSlot(occ)
	if err != nil {
		t.Fatal(err)
	}
	if slot.Table != 25181 || slot.Mark != 0x5145 {
		t.Fatalf("%+v", slot)
	}
}

func TestPoolExhausted(t *testing.T) {
	occ := Occupancy{Marks: map[uint32]string{}, Tables: map[int]string{}}
	for _, tnum := range TablePool {
		occ.Tables[tnum] = "busy"
	}
	if _, err := AllocateSlot(occ); err == nil || !strings.Contains(err.Error(), "slot_conflict") {
		t.Fatalf("err=%v", err)
	}
}

func TestDetectOccupancyUsesRunner(t *testing.T) {
	r := &ScriptedRunner{Responses: map[string]CmdResult{
		"ip rule show": {Stdout: "25100: from all fwmark 0xffffa00 lookup 4096\n"},
	}}
	occ, err := DetectOccupancy(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := occ.Marks[0xffffa00]; !ok {
		t.Fatalf("%+v", occ)
	}
	if _, ok := occ.Tables[4096]; !ok {
		t.Fatalf("%+v", occ)
	}
}
