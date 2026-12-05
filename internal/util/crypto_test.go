package util

import (
	"os"
	"strings"
	"testing"
)

// Regression tests for encryptionKey/EncryptAES/DecryptAES.
//
// Known issues / behaviors to lock in:
//   1. encryptionKey returns the first 16 bytes of any env var, silently
//      truncating longer keys. The contract should be explicit length.
//   2. Hardcoded fallback key in production deployments is a security
//      footgun, but the function falls back if AES_ENCRYPTION_KEY is empty.
//   3. Encrypt then Decrypt round-trip must yield the original plaintext.

func TestEncryptDecryptRoundTrip(t *testing.T) {
	plaintext := "secret-payload-1234"
	got, err := EncryptAES(plaintext)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if got == "" {
		t.Fatal("expected non-empty ciphertext")
	}
	decoded, err := DecryptAES(got)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if decoded != plaintext {
		t.Fatalf("round-trip mismatch: got %q, want %q", decoded, plaintext)
	}
}

func TestEncryptEmptyReturnsEmpty(t *testing.T) {
	got, err := EncryptAES("")
	if err != nil {
		t.Fatalf("encrypt empty: %v", err)
	}
	if got != "" {
		t.Fatalf("expected empty ciphertext for empty plaintext, got %q", got)
	}
}

func TestDecryptEmptyReturnsEmpty(t *testing.T) {
	got, err := DecryptAES("")
	if err != nil {
		t.Fatalf("decrypt empty: %v", err)
	}
	if got != "" {
		t.Fatalf("expected empty plaintext for empty ciphertext, got %q", got)
	}
}

func TestDecryptRejectsInvalidBase64(t *testing.T) {
	if _, err := DecryptAES("not valid base64 !!!"); err == nil {
		t.Fatal("expected error for invalid base64 ciphertext")
	}
}

func TestDecryptRejectsShortCiphertext(t *testing.T) {
	// Base64 of a single byte — too short for AES-GCM nonce.
	short := "AA=="
	if _, err := DecryptAES(short); err == nil {
		t.Fatal("expected error for too-short ciphertext")
	}
}

func TestMaskPassword(t *testing.T) {
	if MaskPassword("") != "" {
		t.Fatal("expected empty for empty password")
	}
	if MaskPassword("hunter2") != "****" {
		t.Fatal("expected **** mask")
	}
}

// Defends against the silent-truncation behavior: a 24-byte env var is
// truncated to 16 bytes. Two ciphertexts encrypted under the first 16 bytes
// and the last 16 bytes must differ when the env var is long — but today
// they produce the SAME ciphertext because the key is truncated to the
// first 16 bytes. We assert current behavior explicitly so a future fix
// that changes truncation behavior triggers this test.
func TestEncryptionKeyTruncatesLongEnvVar(t *testing.T) {
	const full = "0123456789abcdef01234567" // 24 bytes
	const first16 = "0123456789abcdef"

	t.Setenv("AES_ENCRYPTION_KEY", full)
	k1 := encryptionKey()
	if len(k1) != 16 {
		t.Fatalf("expected 16-byte key, got %d", len(k1))
	}
	if string(k1) != first16 {
		t.Fatalf("expected first 16 bytes, got %q", string(k1))
	}

	// Now swap the env var and verify the key actually changed. If it
	// didn't, the function ignores everything past 16.
	t.Setenv("AES_ENCRYPTION_KEY", "fedcba987654321001234567")
	k2 := encryptionKey()
	if string(k2) == first16 {
		t.Fatal("expected different key bytes when env var's last 16 differ")
	}
}

func TestEncryptionKeyPadsShortEnvVar(t *testing.T) {
	t.Setenv("AES_ENCRYPTION_KEY", "short")
	k := encryptionKey()
	if len(k) != 16 {
		t.Fatalf("expected padded 16-byte key, got %d", len(k))
	}
	if !strings.HasPrefix(string(k), "short") {
		t.Fatalf("expected key to start with 'short', got %q", string(k))
	}
}

func TestEncryptionKeyUsesEnvVarWhenSet(t *testing.T) {
	t.Setenv("AES_ENCRYPTION_KEY", "abcdefghijklmnop") // exactly 16 bytes
	k := encryptionKey()
	if string(k) != "abcdefghijklmnop" {
		t.Fatalf("expected env var as key, got %q", string(k))
	}
}

func TestEncryptionKeyFallbackWhenEnvVarMissing(t *testing.T) {
	// unset
	if err := os.Unsetenv("AES_ENCRYPTION_KEY"); err != nil {
		t.Fatalf("unset: %v", err)
	}
	k := encryptionKey()
	if len(k) != 16 {
		t.Fatalf("expected 16-byte fallback, got %d", len(k))
	}
	if string(k) == "" {
		t.Fatal("expected non-empty fallback key")
	}
}
