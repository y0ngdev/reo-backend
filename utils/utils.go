package utils

import (
	"crypto/sha256"
	"strings"

	"github.com/segmentio/ksuid"
)

func NewID(prefix string) string {
	id := ksuid.New()
	prefix = strings.ToLower(prefix)

	return prefix + id.String()
}

// HashSecret hashes an API key or session token for storage. They are long and
// random, so they need no salt or slow hash. Do not use it for passwords.
func HashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}
