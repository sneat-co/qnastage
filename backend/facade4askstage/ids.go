package facade4askstage

import (
	"crypto/sha256"
	"io"
	"strings"

	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// randomString draws n characters of alphabet from the facade's
// cryptographic source, without modulo bias.
func (f *Facade) randomString(alphabet string, n int) (string, error) {
	limit := 256 - 256%len(alphabet)
	out := make([]byte, 0, n)
	buf := make([]byte, n)
	for len(out) < n {
		if _, err := io.ReadFull(f.random, buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) < limit && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out), nil
}

// randomInt draws an int in [0, n) for picking a vote tally.
func (f *Facade) randomInt(n int) (int, error) {
	var b [2]byte
	limit := 65536 - 65536%n
	for {
		if _, err := io.ReadFull(f.random, b[:]); err != nil {
			return 0, err
		}
		v := int(b[0])<<8 | int(b[1])
		if v < limit {
			return v % n, nil
		}
	}
}

// newStampID is "st_" + 20 random characters (Appendix B, stampID).
func (f *Facade) newStampID() (string, error) {
	s, err := f.randomString(base62, 20)
	return "st_" + s, err
}

// validCode reports whether code has the Sheet D form: 6 characters of the
// code alphabet.
func validCode(code string) bool {
	if len(code) != const4askstage.ShowCodeLength {
		return false
	}
	for _, c := range code {
		if !strings.ContainsRune(const4askstage.ShowCodeAlphabet, c) {
			return false
		}
	}
	return true
}

// cutTarget splits a code claim's targetID, "{spaceID}/{happeningID}".
func cutTarget(targetID string) (coretypes.SpaceID, string, bool) {
	spaceID, happeningID, ok := strings.Cut(targetID, "/")
	if !ok || spaceID == "" || happeningID == "" {
		return "", "", false
	}
	return coretypes.SpaceID(spaceID), happeningID, true
}

// questionID is "q_" + 18 base62 characters of SHA-256(userID, NUL,
// requestID): 20 bytes, a one-way hash of the author and the request ID
// (Appendix A, Question; docs/slice1-plan.md item 4).
func questionID(userID, requestID string) string {
	sum := sha256.Sum256([]byte(userID + "\x00" + requestID))
	out := make([]byte, 0, 20)
	out = append(out, 'q', '_')
	for _, b := range sum[:18] {
		out = append(out, base62[int(b)%len(base62)])
	}
	return string(out)
}
