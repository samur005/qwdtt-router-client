package profiles

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseWdttColon(t *testing.T) {
	p, err := ParseLink("wdtt://203.0.113.10:56000:56001:9000:s3cret:h1,h2#Home")
	if err != nil {
		t.Fatal(err)
	}
	if p.Host != "203.0.113.10" || p.DTLSPort != 56000 || p.WGPort != 56001 || p.ListenPort != 9000 {
		t.Fatalf("%+v", p)
	}
	if p.Password != "s3cret" || p.Name != "Home" || len(p.Hashes) != 2 || p.Hashes[1] != "h2" {
		t.Fatalf("%+v", p)
	}
	if p.Format != "wdtt-colon" {
		t.Fatalf("format %s", p.Format)
	}
}

func TestParseQwdttConfig(t *testing.T) {
	p, err := ParseLink("qwdtt://config?name=Дом&peer=1.2.3.4:56000&pass=secret&hashes=abc,def&workers=18&port=9000")
	if err != nil {
		t.Fatal(err)
	}
	if p.Host != "1.2.3.4" || p.DTLSPort != 56000 || p.Password != "secret" || p.Workers != 18 || p.Name != "Дом" {
		t.Fatalf("%+v", p)
	}
	if len(p.Hashes) != 2 {
		t.Fatalf("hashes %v", p.Hashes)
	}
}

func TestParseQwdttWorkersInvalid(t *testing.T) {
	_, err := ParseLink("qwdtt://config?peer=1.2.3.4:56000&pass=x&hashes=h&workers=10")
	if err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Fatalf("err=%v", err)
	}
}

func TestParseWdttBase64JSON(t *testing.T) {
	obj := map[string]any{"ip": "10.0.0.1", "dtls": 56000, "pass": "pw", "hash": "hhhh", "name": "X"}
	b, _ := json.Marshal(obj)
	link := "wdtt://" + base64.StdEncoding.EncodeToString(b)
	p, err := ParseLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if p.Host != "10.0.0.1" || p.Password != "pw" || p.Hashes[0] != "hhhh" || p.Format != "wdtt-base64-json" {
		t.Fatalf("%+v", p)
	}
}

func TestRejectVKJoinAndUnknown(t *testing.T) {
	if _, err := ParseLink("https://vk.com/call/join/abc"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParseLink("csqtt://nope"); err == nil {
		t.Fatal("expected unsupported")
	}
}

func TestParseSubscription(t *testing.T) {
	body := []byte(`{"subscriptionName":"My VPN","profiles":[{"name":"A","peer":"1.2.3.4:56000","hashes":"h1,h2","pass":"pw","workers":9}]}`)
	sub, err := ParseSubscriptionBody(body)
	if err != nil {
		t.Fatal(err)
	}
	links, err := EntriesToLinks(sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Host != "1.2.3.4" || links[0].Password != "pw" || len(links[0].Hashes) != 2 {
		t.Fatalf("%+v", links)
	}
	// hashes required
	_, err = ParseSubscriptionBody([]byte(`{"profiles":[{"name":"A","peer":"1.2.3.4:56000","pass":"pw"}]}`))
	if err != nil {
		// ParseSubscriptionBody only checks presence of profiles; EntriesToLinks checks hashes
	}
	sub2, _ := ParseSubscriptionBody([]byte(`{"profiles":[{"name":"A","peer":"1.2.3.4:56000","pass":"pw"}]}`))
	if _, err := EntriesToLinks(sub2); err == nil {
		t.Fatal("expected hashes required")
	}
	enc := base64.StdEncoding.EncodeToString(body)
	sub3, err := ParseSubscriptionBody([]byte(enc))
	if err != nil || sub3.SubscriptionName != "My VPN" {
		t.Fatalf("b64: %v %+v", err, sub3)
	}
}

func TestNormalizeJoinHash(t *testing.T) {
	p, err := ParseLink("qwdtt://config?peer=1.2.3.4:56000&pass=x&hashes=https://vk.com/call/join/ABCdef")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Hashes) != 1 || p.Hashes[0] != "ABCdef" {
		t.Fatalf("%v", p.Hashes)
	}
}

func TestMask(t *testing.T) {
	if MaskString("pw") != Mask {
		t.Fatal()
	}
	if MaskString("") != "" {
		t.Fatal()
	}
	got := MaskList([]string{"a", ""})
	if got[0] != Mask || got[1] != "" {
		t.Fatalf("%v", got)
	}
	v := MaskValue(map[string]any{"password": "secret", "host": "h", "hashes": []any{"h1"}})
	m := v.(map[string]any)
	if m["password"] != Mask || m["host"] != "h" {
		t.Fatalf("%v", m)
	}
	if MaskText("peer=1&pass=secret&x=1") == "peer=1&pass=secret&x=1" {
		t.Fatal("expected redaction")
	}
}
