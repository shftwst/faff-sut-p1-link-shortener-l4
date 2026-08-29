// Package code generates short link codes.
package code

import "crypto/rand"

// alphabet is the 62-character base62 set matching ^[0-9A-Za-z]{7}$.
const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// Length is the fixed code length.
const Length = 7

// New returns a fresh Length-character base62 code drawn from crypto/rand.
//
// It uses rejection sampling so the mapping from random byte to alphabet index
// is uniform (no modulo bias): 256 = 4*62 + 8, so bytes 248..255 are rejected
// and only bytes 0..247 (four full residue classes each) are used.
func New() (string, error) {
	const limit = 62 * 4 // 248
	out := make([]byte, Length)
	buf := make([]byte, 1)
	for i := 0; i < Length; {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		if buf[0] >= limit {
			continue
		}
		out[i] = alphabet[buf[0]%62]
		i++
	}
	return string(out), nil
}
