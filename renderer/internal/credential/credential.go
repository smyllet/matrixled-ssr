// Package credential parses the tokens of docs/adr/0012-format-des-tokens.md and
// verifies their secret against the hash the platform replicates.
package credential

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/scrypt"
)

// Scopes of a token: its first part.
const (
	ScopeDevice   = "mxd"
	ScopeRenderer = "mxr"
)

const (
	// maxCost bounds N×r×p, hence both the memory and the time of a
	// verification: 128 bytes each, 32 MiB in total. The platform uses half.
	maxCost = 1 << 18

	// A short key would be matched by chance, an empty one by any secret.
	minKeySize = 16
	maxKeySize = 128

	maxConcurrent = 4
)

// Token is a parsed credential. The secret must never be logged.
type Token struct {
	Prefix string
	Secret string
}

// Parse splits a token of the given scope. It does not tell what is wrong, for
// the caller not to repeat a part of a credential.
func Parse(token, scope string) (Token, bool) {
	parts := strings.Split(token, "_")
	if len(parts) != 3 || parts[0] != scope || parts[1] == "" || parts[2] == "" {
		return Token{}, false
	}
	return Token{Prefix: parts[1], Secret: parts[2]}, true
}

// Verifier bounds the number of simultaneous computations, each of which holds
// 16 MiB with the parameters of the platform.
type Verifier struct {
	slots chan struct{}
}

func NewVerifier() *Verifier {
	return &Verifier{slots: make(chan struct{}, min(runtime.GOMAXPROCS(0), maxConcurrent))}
}

// Verify tells whether the secret matches a PHC scrypt hash. The error is that of
// ctx when no slot was free in time; otherwise the hash itself is unusable.
func (v *Verifier) Verify(ctx context.Context, secret, hash string) (bool, error) {
	h, err := parseHash(hash)
	if err != nil {
		return false, err
	}
	select {
	case v.slots <- struct{}{}:
		defer func() { <-v.slots }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	key, err := scrypt.Key([]byte(secret), h.salt, h.n, h.r, h.p, len(h.key))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(key, h.key) == 1, nil
}

type scryptHash struct {
	n, r, p   int
	salt, key []byte
}

// parseHash reads $scrypt$n=…,r=…,p=…$salt$key. Its errors do not quote the hash.
func parseHash(hash string) (scryptHash, error) {
	var h scryptHash
	parts := strings.Split(hash, "$")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "scrypt" {
		return h, errors.New("not a PHC scrypt hash")
	}
	if _, err := fmt.Sscanf(parts[2], "n=%d,r=%d,p=%d", &h.n, &h.r, &h.p); err != nil ||
		parts[2] != fmt.Sprintf("n=%d,r=%d,p=%d", h.n, h.r, h.p) {
		return h, errors.New("invalid scrypt parameters")
	}
	// Each one is bounded first, and the product is 64-bit even where int is not:
	// it would overflow.
	for _, parameter := range []int{h.n, h.r, h.p} {
		if parameter < 1 || parameter > maxCost {
			return h, errors.New("scrypt parameters out of bounds")
		}
	}
	if int64(h.n)*int64(h.r)*int64(h.p) > maxCost {
		return h, errors.New("scrypt parameters too expensive")
	}
	var err error
	if h.salt, err = base64.RawStdEncoding.DecodeString(parts[3]); err != nil {
		return h, errors.New("invalid scrypt salt")
	}
	if h.key, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil {
		return h, errors.New("invalid scrypt key")
	}
	if len(h.key) < minKeySize || len(h.key) > maxKeySize {
		return h, errors.New("scrypt key size out of bounds")
	}
	return h, nil
}
