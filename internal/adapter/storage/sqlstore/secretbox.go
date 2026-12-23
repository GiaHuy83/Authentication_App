package sqlstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"os"
	"strings"
)

const encPrefix = "enc:v1:"

func resolveConnectorEncKey() []byte {
	for _, envName := range []string{"CONFIG_ENCRYPTION_KEY", "ENCRYPTION_KEY", "ADMIN_TOKEN", "DEX_ADMIN_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			sum := sha256.Sum256([]byte("aegis-connector-aes256gcm:" + v))
			return sum[:]
		}
	}
	return nil
}

// encryptConnectorConfig encrypts raw connector JSON bytes using AES-256-GCM.
func encryptConnectorConfig(raw []byte) string {
	if len(raw) == 0 {
		return "{}"
	}
	key := resolveConnectorEncKey()
	if len(key) == 0 {
		return string(raw)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return string(raw)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return string(raw)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return string(raw)
	}
	sealed := gcm.Seal(nonce, nonce, raw, nil)
	return encPrefix + base64.StdEncoding.EncodeToString(sealed)
}

// decryptConnectorConfig transparently decrypts AES-256-GCM strings and remains
// backward-compatible with legacy plaintext JSON rows.
func decryptConnectorConfig(stored string) []byte {
	if !strings.HasPrefix(stored, encPrefix) {
		return []byte(stored)
	}
	key := resolveConnectorEncKey()
	if len(key) == 0 {
		return []byte("{}")
	}
	sealed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encPrefix))
	if err != nil {
		return []byte("{}")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return []byte("{}")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(sealed) <= gcm.NonceSize() {
		return []byte("{}")
	}
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
	if err != nil {
		return []byte("{}")
	}
	return plain
}
