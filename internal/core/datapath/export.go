package datapath

// DeriveWrapKey is the WDTT-WRAP-v1 key derivation:
// HKDF-SHA256(secret=password, salt="WDTT-WRAP-v1", info="rtp-obfs/chacha20poly1305").
func DeriveWrapKey(password string) ([]byte, error) {
	return deriveWrapKey(password)
}

// WrapKeySize is the WRAP-v1 key length in bytes.
const WrapKeySize = wrapKeyLen

// WrapObfsPacket and UnwrapObfsPacket expose the RTP-obfs AEAD for tests.
func WrapObfsPacket(key, payload []byte, cfg *ObfsConfig, state *ObfsState) ([]byte, error) {
	return obfsWrapPacket(key, payload, cfg, state)
}

func UnwrapObfsPacket(key, wire, dst []byte) (int, error) {
	return obfsUnwrapPacket(key, wire, dst)
}
