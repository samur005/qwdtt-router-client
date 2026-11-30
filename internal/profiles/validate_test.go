package profiles

import "testing"

func TestProfileValidate(t *testing.T) {
	ok := Profile{Name: "A", Host: "1.2.3.4", Password: "p", Hashes: []string{"h"}, Workers: 9, DTLSPort: 56000}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := ok
	bad.Password = ""
	if err := bad.Validate(); err == nil {
		t.Fatal("password required")
	}
	bad = ok
	bad.Hashes = nil
	if err := bad.Validate(); err == nil {
		t.Fatal("hashes required")
	}
	bad = ok
	bad.Workers = 10
	if err := bad.Validate(); err == nil {
		t.Fatal("workers multiple")
	}
}

func TestFromParsedLink(t *testing.T) {
	p, err := ParseLink("wdtt://203.0.113.10:56000:56001:9000:s3cret:h1,h2#Home")
	if err != nil {
		t.Fatal(err)
	}
	prof := FromLink(p, "id1")
	if err := prof.Validate(); err != nil {
		t.Fatal(err)
	}
	pub := prof.Public()
	if pub["password"] != Mask || pub["host"] != "203.0.113.10" {
		t.Fatalf("%v", pub)
	}
	hs, ok := pub["hashes"].([]string)
	if !ok || len(hs) != 2 || hs[0] != Mask {
		t.Fatalf("%v", pub["hashes"])
	}
}
