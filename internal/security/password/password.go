// Package password hashes passwords with argon2id and still accepts bcrypt
// hashes carried over from the old AJudge, so imported users can log in.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// Parameters follow the OWASP recommendation for argon2id.
const (
	memoryKiB  = 19 * 1024
	iterations = 2
	threads    = 1
	saltLen    = 16
	keyLen     = 32
)

var errMalformed = errors.New("password: malformed hash")

// Hash returns an encoded argon2id hash in the standard PHC format.
func Hash(plain string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(plain), salt, iterations, memoryKiB, threads, keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, iterations, threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify checks plain against encoded. needsRehash is true when the hash is
// valid but old (bcrypt, or weaker argon2 parameters), so the caller should
// store a fresh Hash.
func Verify(plain, encoded string) (ok, needsRehash bool, err error) {
	if strings.HasPrefix(encoded, "$2a$") || strings.HasPrefix(encoded, "$2b$") || strings.HasPrefix(encoded, "$2y$") {
		err := bcrypt.CompareHashAndPassword([]byte(encoded), []byte(plain))
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return false, false, nil
		}
		if err != nil {
			return false, false, err
		}
		return true, true, nil
	}

	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, false, errMalformed
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false, false, errMalformed
	}
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, false, errMalformed
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, false, errMalformed
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, false, errMalformed
	}
	got := argon2.IDKey([]byte(plain), salt, t, m, p, uint32(len(want)))
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return false, false, nil
	}
	stale := version != argon2.Version || m < memoryKiB || t < iterations || len(want) < keyLen
	return true, stale, nil
}

// dummyHash is verified when a user does not exist, so a failed login takes
// the same time whether or not the username is registered.
var dummyHash, _ = Hash("not-a-real-password")

// Burn spends the same work as a real Verify.
func Burn(plain string) { _, _, _ = Verify(plain, dummyHash) }
