package keenetic

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Reserved system resources that this client must never use (see ARCHITECTURE / RESEARCH).
var (
	ForbiddenMarks = []uint32{0x3001, 0xffffa00, 0xffffaaa}
	ForbiddenTables = []int{301, 4096, 16386, 16394}

	PreferredTable = 25180
	PreferredMark  = uint32(0x5144)
	TablePool      = []int{25180, 25181, 25182, 25183, 25184, 25185, 25186, 25187, 25188, 25189}
	MarkPool       = []uint32{0x5144, 0x5145, 0x5146, 0x5147, 0x5148, 0x5149, 0x514a, 0x514b, 0x514c, 0x514d, 0x514e, 0x514f}

	ChainPrefix = "QWDTT_"
	TUNName     = "qwdtt0"
)

type Occupancy struct {
	Marks  map[uint32]string
	Tables map[int]string
}

func IsForbiddenMark(m uint32) bool {
	for _, f := range ForbiddenMarks {
		if m == f {
			return true
		}
	}
	return false
}

func IsForbiddenTable(t int) bool {
	for _, f := range ForbiddenTables {
		if t == f {
			return true
		}
	}
	return false
}

func ParseIPRules(stdout string) Occupancy {
	occ := Occupancy{Marks: map[uint32]string{}, Tables: map[int]string{}}
	sc := bufio.NewScanner(strings.NewReader(stdout))
	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)
		for i, f := range fields {
			if (f == "fwmark" || f == "mark") && i+1 < len(fields) {
				m, err := parseMark(fields[i+1])
				if err == nil {
					occ.Marks[m] = line
				}
			}
			if f == "lookup" && i+1 < len(fields) {
				t, err := strconv.Atoi(fields[i+1])
				if err == nil {
					occ.Tables[t] = line
				}
			}
		}
	}
	return occ
}

func parseMark(s string) (uint32, error) {
	s = strings.Split(s, "/")[0]
	var v uint64
	var err error
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		v, err = strconv.ParseUint(s[2:], 16, 32)
	} else {
		v, err = strconv.ParseUint(s, 10, 32)
	}
	return uint32(v), err
}

type Slot struct {
	Table int
	Mark  uint32
}

func (s Slot) MarkHex() string { return fmt.Sprintf("0x%x", s.Mark) }

func AllocateSlot(occ Occupancy) (Slot, error) {
	table := 0
	for _, t := range TablePool {
		if IsForbiddenTable(t) {
			continue
		}
		if _, used := occ.Tables[t]; !used {
			table = t
			break
		}
	}
	if table == 0 {
		return Slot{}, fmt.Errorf("slot_conflict: no free routing table in pool %v", TablePool)
	}
	var mark uint32
	var found bool
	for _, m := range MarkPool {
		if IsForbiddenMark(m) {
			continue
		}
		if _, used := occ.Marks[m]; !used {
			mark = m
			found = true
			break
		}
	}
	if !found {
		return Slot{}, fmt.Errorf("slot_conflict: no free fwmark in pool")
	}
	return Slot{Table: table, Mark: mark}, nil
}

func DetectOccupancy(ctx context.Context, r Runner) (Occupancy, error) {
	out, stderr, err := r.Run(ctx, "ip", "rule", "show")
	if err != nil {
		return Occupancy{}, fmt.Errorf("ip rule show: %v %s", err, stderr)
	}
	occ := ParseIPRules(out)
	// also inspect route tables listed in /etc/iproute2/rt_tables if present — best effort
	tout, _, _ := r.Run(ctx, "ip", "route", "show", "table", "all")
	sc := bufio.NewScanner(strings.NewReader(tout))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "table "); i >= 0 {
			rest := strings.Fields(line[i+6:])
			if len(rest) > 0 {
				if t, err := strconv.Atoi(rest[0]); err == nil {
					if _, ok := occ.Tables[t]; !ok {
						occ.Tables[t] = line
					}
				}
			}
		}
	}
	return occ, nil
}

func RejectIfForbiddenRequested(table int, mark uint32) error {
	if IsForbiddenTable(table) {
		return fmt.Errorf("slot_conflict: table %d is reserved by the system and must not be used", table)
	}
	if IsForbiddenMark(mark) {
		return fmt.Errorf("slot_conflict: fwmark 0x%x is reserved by the system and must not be used", mark)
	}
	return nil
}
