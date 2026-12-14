package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"

	"golang.org/x/crypto/argon2"
)

const saltSize = 16
const digestSize = 32

func randomValue() string {
	data := make([]byte, 32)
	rand.Read(data)
	return base64.RawURLEncoding.EncodeToString(data)
}

func digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

func passwordHash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, digestSize)
}

func newPassword(password string) []byte {
	salt := make([]byte, saltSize)
	rand.Read(salt)
	return append(salt, passwordHash(password, salt)...)
}

func verifyPassword(password string, stored []byte) bool {
	valid := len(stored) == saltSize+digestSize
	if !valid {
		stored = make([]byte, saltSize+digestSize)
	}
	hash := passwordHash(password, stored[:saltSize])
	return subtle.ConstantTimeCompare(hash, stored[saltSize:]) == 1 && valid
}
