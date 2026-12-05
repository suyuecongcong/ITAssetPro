package handler

import "testing"

// Regression test for validatePasswordComplexity.
//
// The function uses len(password) which counts BYTES, not runes. For UTF-8
// passwords (e.g. Chinese, emoji), byte length != rune length. The check must
// count runes so a user with a Chinese password is correctly told how many
// characters their password has.
//
// Examples of the bug:
//
//   - "密码密码aA1" — 6 Chinese + 2 ASCII = 12 bytes, 8 runes. With byte
//     count, len() = 12 ≥ 8 so it passes, which is the desired outcome by
//     accident. But the error message says "8位" (8 characters) while the
//     system actually accepted a 12-byte password whose effective strength
//     differs from 8 ASCII chars.
//
//   - "Aa1" + 5 emoji = 22 bytes but 8 runes. Byte count accepts it.
//     That's actually OK behavior, but the failure message for too-short
//     passwords is misleading.
//
// The fixed behavior: count runes for length, keep the existing
// uppercase / lowercase / digit checks (which already operate rune-wise).
func TestValidatePasswordComplexity_AcceptsChinesePasswordOfEightRunes(t *testing.T) {
	// Multi-byte runes plus upper, lower, and digit so all complexity rules pass.
	pwd := "密码密码密码密Aa1"
	if got := len([]rune(pwd)); got < 8 {
		t.Fatalf("test setup: expected at least 8 runes, got %d", got)
	}
	if err := validatePasswordComplexity(pwd); err != nil {
		t.Fatalf("expected Chinese-mixed password to be accepted, got %v", err)
	}
}

func TestValidatePasswordComplexity_RejectsTooShortByRunes(t *testing.T) {
	// 3 Chinese chars = 9 bytes but only 3 runes.
	pwd := "密码a"
	if err := validatePasswordComplexity(pwd); err == nil {
		t.Fatal("expected 3-rune password to be rejected")
	}
}

func TestValidatePasswordComplexity_RejectsMissingUppercase(t *testing.T) {
	if err := validatePasswordComplexity("abcdefg1"); err == nil {
		t.Fatal("expected rejection for missing uppercase")
	}
}

func TestValidatePasswordComplexity_RejectsMissingLowercase(t *testing.T) {
	if err := validatePasswordComplexity("ABCDEFG1"); err == nil {
		t.Fatal("expected rejection for missing lowercase")
	}
}

func TestValidatePasswordComplexity_RejectsMissingDigit(t *testing.T) {
	if err := validatePasswordComplexity("Abcdefgh"); err == nil {
		t.Fatal("expected rejection for missing digit")
	}
}

func TestValidatePasswordComplexity_AcceptsStrongAscii(t *testing.T) {
	if err := validatePasswordComplexity("Abcdefg1"); err != nil {
		t.Fatalf("expected strong ASCII password accepted, got %v", err)
	}
}

// Bug: validatePasswordComplexity uses len(password) which counts bytes. A
// short multi-byte password (e.g. 4 Chinese characters = 12 bytes) is
// wrongly accepted because 12 ≥ 8. It must count runes so the 8-character
// requirement matches the message and the security policy.
func TestValidatePasswordComplexity_RejectsTooShortChineseByBytesButNotRunes(t *testing.T) {
	// 4 Chinese characters + 3 ASCII (upper/digit) = 7 runes, ~14 bytes.
	// byte length says "fine" (14 ≥ 8); rune count says "reject".
	pwd := "密密密密Ab1"
	if err := validatePasswordComplexity(pwd); err == nil {
		t.Fatal("expected 7-rune password to be rejected (current bug: accepted via byte count)")
	}
}
