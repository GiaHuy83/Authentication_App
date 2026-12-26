package crypto

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("SuperSecret!2026")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if !VerifyPassword("SuperSecret!2026", hash) {
		t.Fatal("VerifyPassword failed for correct password")
	}
	if VerifyPassword("WrongPassword", hash) {
		t.Fatal("VerifyPassword succeeded for wrong password")
	}
}

func TestPBKDF2SHA256_RFC6070Vector(t *testing.T) {
	// Standard PBKDF2-HMAC-SHA256 vector: password="password", salt="salt", c=4096, dkLen=32
	// Expected: c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a
	dk := pbkdf2SHA256([]byte("password"), []byte("salt"), 4096, 32)
	got := hex.EncodeToString(dk)
	const want = "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"
	if got != want {
		t.Fatalf("pbkdf2SHA256 mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestVerifyPassword_RejectsInvalidParameters(t *testing.T) {
	validSalt := base64.RawStdEncoding.EncodeToString([]byte("1234567890123456"))
	validDK := base64.RawStdEncoding.EncodeToString(make([]byte, 32))

	cases := []struct {
		name string
		hash string
	}{
		{"empty_salt", "pbkdf2_sha256$100000$$" + validDK},
		{"empty_dk", "pbkdf2_sha256$100000$" + validSalt + "$"},
		{"iter_too_low", "pbkdf2_sha256$500$" + validSalt + "$" + validDK},
		{"iter_too_high", "pbkdf2_sha256$2000000$" + validSalt + "$" + validDK},
		{"bad_prefix", "bcrypt$100000$" + validSalt + "$" + validDK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if VerifyPassword("anything", tc.hash) {
				t.Fatalf("expected VerifyPassword to reject %s (%q)", tc.name, tc.hash)
			}
		})
	}
}
