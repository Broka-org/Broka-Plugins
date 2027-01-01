// Package sealed validates browser-sealed messages. The server knows the
// public directory and delivery targets, never the users' decryption keys.
package sealed

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"sort"
	"strings"
)

const MaxRecipients = 256

type Public struct {
	Box  string `json:"box"`
	Sign string `json:"sign"`
}
type Vault struct {
	Public
	Salt  string `json:"salt"`
	IV    string `json:"iv"`
	Vault string `json:"vault"`
}

func binary(v string, min, max int) []byte {
	if len(v) > max*2+4 {
		return nil
	}
	b, err := base64.StdEncoding.Strict().DecodeString(v)
	if err != nil || len(b) < min || len(b) > max || base64.StdEncoding.EncodeToString(b) != v {
		return nil
	}
	return b
}
func signing(v string) *ecdsa.PublicKey {
	key, err := x509.ParsePKIXPublicKey(binary(v, 90, 110))
	p, ok := key.(*ecdsa.PublicKey)
	if err != nil || !ok || p.Curve != elliptic.P256() {
		return nil
	}
	return p
}
func (v Vault) Valid() bool {
	key, err := x509.ParsePKIXPublicKey(binary(v.Box, 400, 480))
	p, ok := key.(*rsa.PublicKey)
	return err == nil && ok && p.N.BitLen() == 3072 && p.E == 65537 && signing(v.Sign) != nil && binary(v.IV, 12, 12) != nil && binary(v.Salt, 16, 16) != nil && binary(v.Vault, 1800, 8192) != nil
}

// All signed values are bounded ASCII strings. The exact compact wire
// representation is checked before storage to exclude unsigned extra fields.
type Envelope struct {
	Version int    `json:"v"`
	From    string `json:"from"`
	Scope   string `json:"scope"`
	Nonce   string `json:"nonce"`
	IV      string `json:"iv"`
	Body    string `json:"body"`
	Public
	Keys [][2]string `json:"keys"`
	Sig  string      `json:"sig"`
}

func (e Envelope) Signed() []byte {
	b, _ := json.Marshal([]any{"broka.messenger.v1", e.From, e.Scope, e.Nonce, e.IV, e.Body, e.Box, e.Sign, e.Keys})
	return b
}
func Verify(raw, uid, scope string, peers map[string]Public, limit int) (string, bool) {
	if len(raw) > 172000 || len(peers) == 0 || len(peers) > MaxRecipients {
		return "", false
	}
	var e Envelope
	if json.Unmarshal([]byte(raw), &e) != nil || e.Version != 1 || e.From != uid || e.Scope != scope || len(e.Keys) != len(peers) || e.Public != peers[uid] {
		return "", false
	}
	pk := signing(e.Sign)
	sig := binary(e.Sig, 64, 64)
	if pk == nil || sig == nil || binary(e.Nonce, 16, 16) == nil || binary(e.IV, 12, 12) == nil || binary(e.Body, 17, 4*limit+16) == nil {
		return "", false
	}
	want := make([]string, 0, len(peers))
	for id := range peers {
		want = append(want, id)
	}
	sort.Strings(want)
	for i, pair := range e.Keys {
		if pair[0] != want[i] || binary(pair[1], 384, 384) == nil {
			return "", false
		}
	}
	canonical, _ := json.Marshal(e)
	if !bytes.Equal(canonical, []byte(raw)) || strings.ContainsAny(raw, "\r\n") {
		return "", false
	}
	h := sha256.Sum256(e.Signed())
	if !ecdsa.Verify(pk, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return "", false
	}
	return e.Nonce, true
}
