package datapath

import (
	"bytes"
	"crypto/sha256"
	"io"
	"testing"
	"unsafe"

	"golang.org/x/crypto/hkdf"
)

func TestDeriveWrapKeyWDTTV1(t *testing.T) {
	key, err := DeriveWrapKey("test-password")
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != WrapKeySize || WrapKeySize != 32 {
		t.Fatalf("len %d", len(key))
	}
	want := make([]byte, 32)
	r := hkdf.New(sha256.New, []byte("test-password"), []byte("WDTT-WRAP-v1"), []byte("rtp-obfs/chacha20poly1305"))
	if _, err := io.ReadFull(r, want); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(key, want) {
		t.Fatalf("HKDF mismatch")
	}
	key2, _ := DeriveWrapKey("test-password")
	if !bytes.Equal(key, key2) {
		t.Fatal("not deterministic")
	}
	if _, err := DeriveWrapKey(""); err == nil {
		t.Fatal("empty password")
	}
}

func TestWrapUnwrapRoundTrip(t *testing.T) {
	key, err := DeriveWrapKey("wrap-secret")
	if err != nil {
		t.Fatal(err)
	}
	cfg := NewObfsConfig("audio")
	st := NewObfsState()
	payload := []byte("hello-qwdtt-datapath")
	wire, err := WrapObfsPacket(key, payload, cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(wire, payload) {
		t.Fatal("ciphertext equals plaintext")
	}
	dst := make([]byte, 2048)
	n, err := UnwrapObfsPacket(key, wire, dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dst[:n], payload) {
		t.Fatalf("got %q", dst[:n])
	}
	// wrong key must fail
	bad, _ := DeriveWrapKey("other-secret")
	if _, err := UnwrapObfsPacket(bad, wire, dst); err == nil {
		t.Fatal("expected auth failure")
	}
}

func TestStreamCredentialsCacheAtomicAlignment(t *testing.T) {
	var c StreamCredentialsCache
	off := unsafe.Offsetof(c.lastErrorTime)
	if off != 0 {
		t.Fatalf("lastErrorTime must be the first field for 32-bit atomic alignment, offset=%d", off)
	}
	if unsafe.Alignof(c.lastErrorTime) < 8 {
		t.Fatalf("atomic.Int64 alignment %d", unsafe.Alignof(c.lastErrorTime))
	}
}
