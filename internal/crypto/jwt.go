package crypto

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"dex-auth/internal/domain"
)

// JWK represents a public RSA JSON Web Key (RFC 7517).
type JWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// JWKS represents a JSON Web Key Set served at /keys.
type JWKS struct {
	Keys []JWK `json:"keys"`
}

// GenerateRSAKey creates a new 2048-bit RSA key pair and a random key ID.
func GenerateRSAKey() (string, *rsa.PrivateKey, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", nil, fmt.Errorf("generate rsa key: %w", err)
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return "", nil, fmt.Errorf("generate kid: %w", err)
	}
	return hex.EncodeToString(idBytes), priv, nil
}

// PublicKeyToJWK converts an RSA public key into a JWK struct.
func PublicKeyToJWK(kid string, pub *rsa.PublicKey) JWK {
	n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
	return JWK{
		Kty: "RSA",
		Kid: kid,
		Use: "sig",
		Alg: "RS256",
		N:   n,
		E:   e,
	}
}

// BuildJWKS builds the public JWKS from current and non-expired verification keys.
func BuildJWKS(keys domain.SigningKeys, now time.Time) JWKS {
	out := JWKS{Keys: make([]JWK, 0, 1+len(keys.VerificationKeys))}
	if keys.PublicKey != nil && keys.KeyID != "" {
		out.Keys = append(out.Keys, PublicKeyToJWK(keys.KeyID, keys.PublicKey))
	}
	for _, vk := range keys.VerificationKeys {
		if vk.PublicKey != nil && vk.Expiry.After(now) {
			out.Keys = append(out.Keys, PublicKeyToJWK(vk.KeyID, vk.PublicKey))
		}
	}
	return out
}

// SignRS256 signs an arbitrary JSON-serializable payload into a compact RS256 JWT.
func SignRS256(kid string, priv *rsa.PrivateKey, payload any) (string, error) {
	header := map[string]string{
		"alg": "RS256",
		"typ": "JWT",
		"kid": kid,
	}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("marshal jwt header: %w", err)
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal jwt payload: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(payloadJSON)

	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign jwt: %w", err)
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyRS256 validates an RS256 JWT against active and verification keys and checks expiration.
func VerifyRS256(token string, keys domain.SigningKeys, now time.Time) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed jwt")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid jwt header encoding")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, errors.New("invalid jwt header json")
	}
	if header.Alg != "RS256" {
		return nil, fmt.Errorf("unsupported jwt alg: %s", header.Alg)
	}

	var pub *rsa.PublicKey
	if header.Kid == keys.KeyID && keys.PublicKey != nil {
		pub = keys.PublicKey
	} else {
		for _, vk := range keys.VerificationKeys {
			if vk.KeyID == header.Kid && vk.Expiry.After(now) {
				pub = vk.PublicKey
				break
			}
		}
	}
	if pub == nil {
		return nil, errors.New("unknown or expired signing key")
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid jwt signature encoding")
	}
	signingInput := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signingInput))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sigBytes); err != nil {
		return nil, errors.New("invalid jwt signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid jwt payload encoding")
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("invalid jwt payload json")
	}

	if expRaw, ok := claims["exp"].(float64); ok {
		if now.Unix() > int64(expRaw) {
			return nil, errors.New("token expired")
		}
	}

	return claims, nil
}

// ComputeAtHash computes the OIDC at_hash claim for RS256 (left half of SHA-256).
func ComputeAtHash(accessToken string) string {
	sum := sha256.Sum256([]byte(accessToken))
	return base64.RawURLEncoding.EncodeToString(sum[:len(sum)/2])
}

// EncodeSubject creates a globally unique OIDC "sub" combining (userID, connID)
// so colliding IDs across different connectors never collide.
func EncodeSubject(userID, connID string) string {
	raw, _ := json.Marshal(struct {
		U string `json:"u"`
		C string `json:"c"`
	}{U: userID, C: connID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// RandomToken returns a cryptographically random URL-safe token of nBytes entropy.
func RandomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// VerifyPKCE verifies a PKCE code_verifier against the stored challenge and method.
func VerifyPKCE(challenge, method, verifier string) bool {
	if challenge == "" {
		return true
	}
	if verifier == "" {
		return false
	}
	switch method {
	case "", "plain":
		return subtle.ConstantTimeCompare([]byte(challenge), []byte(verifier)) == 1
	case "S256":
		sum := sha256.Sum256([]byte(verifier))
		computed := base64.RawURLEncoding.EncodeToString(sum[:])
		return subtle.ConstantTimeCompare([]byte(challenge), []byte(computed)) == 1
	default:
		return false
	}
}
