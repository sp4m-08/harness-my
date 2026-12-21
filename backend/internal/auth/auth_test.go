package auth

import (
	"crypto/rand"
	"testing"
	"time"
)

func TestEncryptDecryptAPIKeyAndJWT(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}

	secretAPIKey := "sk-or-v1-example-secret-value-1234"
	ct, nonce, err := EncryptAPIKey(key, secretAPIKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(ct) == secretAPIKey {
		t.Fatalf("ciphertext must not equal plaintext")
	}
	plain, err := DecryptAPIKey(key, ct, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if plain != secretAPIKey {
		t.Fatalf("expected %q, got %q", secretAPIKey, plain)
	}
	if got := KeyHint(secretAPIKey); got != "••••1234" {
		t.Fatalf("unexpected hint: %s", got)
	}

	tok, err := IssueJWT("super-secret", "user-1", "a@b.com", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyJWT("super-secret", tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "user-1" || claims.Email != "a@b.com" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}
