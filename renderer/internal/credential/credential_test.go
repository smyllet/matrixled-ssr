package credential

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/scrypt"
)

func TestParse(t *testing.T) {
	if got, ok := Parse("mxd_abc_secret", ScopeDevice); !ok || got != (Token{"abc", "secret"}) {
		t.Errorf("token = %+v, %v", got, ok)
	}
	for _, token := range []string{"", "mxd", "mxd_abc", "mxd__secret", "mxd_abc_", "mxd_abc_sec_ret", "mxr_abc_secret", " mxd_abc_secret"} {
		if _, ok := Parse(token, ScopeDevice); ok {
			t.Errorf("%q accepted", token)
		}
	}
}

func TestVerifySharedExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "control", "sync_full.json"))
	if err != nil {
		t.Fatal(err)
	}
	var message struct {
		Payload struct {
			Devices []struct {
				TokenHash string `json:"token_hash"`
			}
		}
	}
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatal(err)
	}
	verifier := NewVerifier()
	for i, secret := range []string{strings.Repeat("a1", 32), strings.Repeat("b2", 32)} {
		t.Run(fmt.Sprintf("89-8 the platform's hash %d matches its secret only", i+1), func(t *testing.T) {
			hash := message.Payload.Devices[i].TokenHash
			if ok, err := verifier.Verify(t.Context(), secret, hash); !ok || err != nil {
				t.Errorf("right secret: %v, %v", ok, err)
			}
			if ok, err := verifier.Verify(t.Context(), secret+"0", hash); ok || err != nil {
				t.Errorf("wrong secret: %v, %v", ok, err)
			}
		})
	}
}

func cheapHash(t *testing.T, parameters string) string {
	t.Helper()
	salt := []byte("0123456789abcdef")
	key, err := scrypt.Key([]byte("secret"), salt, 16, 1, 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawStdEncoding.EncodeToString
	return "$scrypt$" + parameters + "$" + encode(salt) + "$" + encode(key)
}

func TestVerifyRefusesUnusableHashes(t *testing.T) {
	verifier := NewVerifier()
	valid := cheapHash(t, "n=16,r=1,p=1")
	if ok, err := verifier.Verify(t.Context(), "secret", valid); !ok || err != nil {
		t.Fatalf("valid hash: %v, %v", ok, err)
	}
	noKey := valid[:strings.LastIndex(valid, "$")+1]
	for name, hash := range map[string]string{
		"empty":                   "",
		"another algorithm":       strings.Replace(valid, "scrypt", "argon2id", 1),
		"too expensive":           cheapHash(t, "n=1048576,r=8,p=1"),
		"an overflowing product":  cheapHash(t, "n=4294967296,r=4294967296,p=1"),
		"each at the bound":       cheapHash(t, "n=262144,r=262144,p=262144"),
		"a product of 2^31":       cheapHash(t, "n=65536,r=128,p=256"),
		"a zero parameter":        cheapHash(t, "n=16,r=0,p=1"),
		"a negative parameter":    cheapHash(t, "n=16,r=-1,p=-1"),
		"not a power of two":      cheapHash(t, "n=15,r=1,p=1"),
		"trailing parameters":     cheapHash(t, "n=16,r=1,p=1,x=1"),
		"an empty key":            noKey,
		"a short key":             noKey + "AAAA",
		"a key that is no base64": noKey + "!!!!",
	} {
		t.Run("89-8 "+name, func(t *testing.T) {
			ok, err := verifier.Verify(t.Context(), "secret", hash)
			if ok || err == nil {
				t.Fatalf("verified = %v, error = %v", ok, err)
			}
			if len(hash) > 0 && strings.Contains(err.Error(), hash) {
				t.Error("the error quotes the hash")
			}
		})
	}
}

func TestVerifyBoundsTheComputations(t *testing.T) {
	verifier := NewVerifier()
	if cap(verifier.slots) > maxConcurrent {
		t.Errorf("%d slots", cap(verifier.slots))
	}
	for range cap(verifier.slots) {
		verifier.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := verifier.Verify(ctx, "secret", cheapHash(t, "n=16,r=1,p=1")); !errors.Is(err, context.Canceled) {
		t.Errorf("89-8 without a free slot: %v", err)
	}
}
