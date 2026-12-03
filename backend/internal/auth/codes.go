package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
)

// CodeDigits is the length of an emailed sign-in code.
const CodeDigits = 6

// NewCode returns a random code of CodeDigits digits, leading zeros kept.
func NewCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// Codes hashes sign-in codes for storage. A plain hash of a 6-digit code
// can be reversed in a moment, so codes are keyed with a server secret:
// a copy of the database alone doesn't reveal live codes.
type Codes struct{ key []byte }

func NewCodes(secret []byte) *Codes {
	// Derive a separate key so token signing and code hashing never share one.
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("binderdex sign-in codes"))
	return &Codes{key: m.Sum(nil)}
}

// Hash binds code to email, so a code is only good for the address it was sent to.
func (c *Codes) Hash(email, code string) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write([]byte(email))
	m.Write([]byte{0})
	m.Write([]byte(code))
	return m.Sum(nil)
}

// Check compares in constant time.
func (c *Codes) Check(email, code string, hash []byte) bool {
	return hmac.Equal(c.Hash(email, code), hash)
}
