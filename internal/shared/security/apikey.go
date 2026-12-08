package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// API keys look like "<prefix>.<secret>", e.g. "pk_live_8Hq2xT.Zm9v...".
// iam.api_keys stores key_prefix (globally unique, used to find the tenant
// before any tenant context exists) and key_hash = sha256(full key), hex.

var ErrMalformedAPIKey = errors.New("malformed API key")

func SplitAPIKey(full string) (prefix string, err error) {
	i := strings.IndexByte(full, '.')
	if i <= 0 || i == len(full)-1 {
		return "", ErrMalformedAPIKey
	}
	return full[:i], nil
}

func HashAPIKey(full string) string {
	sum := sha256.Sum256([]byte(full))
	return hex.EncodeToString(sum[:])
}

func APIKeyMatches(full, storedHash string) bool {
	return subtle.ConstantTimeCompare([]byte(HashAPIKey(full)), []byte(storedHash)) == 1
}

// NewAPIKey generates a key for an environment label ("live" / "test").
// Show the full key to the user once; store only prefix + hash.
func NewAPIKey(env string) (full, prefix, hash string, err error) {
	p := make([]byte, 6)
	s := make([]byte, 32)
	if _, err = rand.Read(p); err != nil {
		return
	}
	if _, err = rand.Read(s); err != nil {
		return
	}
	enc := base64.RawURLEncoding
	prefix = "pk_" + env + "_" + strings.NewReplacer("-", "x", "_", "y").Replace(enc.EncodeToString(p))
	full = prefix + "." + enc.EncodeToString(s)
	return full, prefix, HashAPIKey(full), nil
}
