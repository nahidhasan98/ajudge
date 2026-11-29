package password

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashAndVerify(t *testing.T) {
	h, err := Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$") {
		t.Fatalf("unexpected format %q", h)
	}
	if ok, rehash, err := Verify("correct horse", h); !ok || rehash || err != nil {
		t.Fatalf("ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if ok, _, _ := Verify("wrong", h); ok {
		t.Fatal("wrong password accepted")
	}
	if h2, _ := Hash("correct horse"); h2 == h {
		t.Fatal("salt not random")
	}
}

func TestLegacyBcryptNeedsRehash(t *testing.T) {
	legacy, _ := bcrypt.GenerateFromPassword([]byte("old pass"), bcrypt.MinCost)
	ok, rehash, err := Verify("old pass", string(legacy))
	if !ok || !rehash || err != nil {
		t.Fatalf("ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if ok, _, _ := Verify("nope", string(legacy)); ok {
		t.Fatal("wrong password accepted for bcrypt hash")
	}
}

func TestMalformed(t *testing.T) {
	if _, _, err := Verify("x", "$argon2id$garbage"); err == nil {
		t.Fatal("expected error")
	}
}
