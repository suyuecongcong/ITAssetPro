package util

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Regression test: ParseToken must verify the signing method is HS256.
// Without that check, an attacker can forge a token using alg=none or
// alg=HS256-signed-with-attacker-key and the parser would still validate.
//
// This is the classic "JWT alg confusion" / "alg=none" attack.
func TestParseToken_RejectsAlgNoneToken(t *testing.T) {
	InitJWT("test-secret-must-be-long-enough-for-hmac")

	// Forge a token with alg=none and no signature
	claims := JWTClaims{
		UserID:   999,
		Username: "attacker",
		Role:     "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	signed, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("forge alg=none: %v", err)
	}

	parsed, err := ParseToken(signed)
	if err == nil {
		t.Fatalf("CRITICAL: alg=none token parsed successfully (got userID=%d)", parsed.UserID)
	}
}

// Regression test: ParseToken must verify the signing method is HS256.
// An attacker could also try alg=HS256 with their own secret; the parser
// should reject any algorithm that is not HS256.
//
// Note: golang-jwt/v5's ParseWithClaims already enforces a single algorithm
// match by default (the alg in the header must equal the SigningMethod
// passed in the type assertion). However, by not explicitly checking
// token.Method we leave room for future regressions if the library
// behavior changes. The test below constructs a token whose alg is RS256
// but signs with the HMAC secret, which is the classic algorithm-confusion
// attack pattern.
func TestParseToken_RejectsRSAToken(t *testing.T) {
	InitJWT("test-secret-must-be-long-enough-for-hmac")

	// Build a token with alg=RS256 but sign with the HMAC secret. This
	// is the "alg confusion" attack: the parser might call the HMAC
	// verification with the public key from the token, which happens to
	// be the secret itself. golang-jwt v5 protects against this by
	// requiring the alg header match the verifier method.
	claims := JWTClaims{
		UserID:   999,
		Username: "attacker",
		Role:     "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	// Use NewWithClaims with HS256 then mutate the header. Easier: build
	// a token with explicit alg=RS256 and sign with HMAC.
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tok.Header["alg"] = "RS256"
	signed, err := tok.SignedString(jwtSecret)
	if err != nil {
		t.Fatalf("forge alg-confusion: %v", err)
	}

	parsed, err := ParseToken(signed)
	if err == nil {
		t.Fatalf("CRITICAL: alg=RS256-with-HMAC token parsed (got userID=%d)", parsed.UserID)
	}
}

func TestParseToken_AcceptsValidHS256Token(t *testing.T) {
	InitJWT("test-secret-must-be-long-enough-for-hmac")
	tok, err := GenerateToken(7, "alice", "employee", 1)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	parsed, err := ParseToken(tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.UserID != 7 {
		t.Fatalf("userID = %d, want 7", parsed.UserID)
	}
}

func TestParseToken_RejectsExpiredToken(t *testing.T) {
	InitJWT("test-secret-must-be-long-enough-for-hmac")
	claims := JWTClaims{
		UserID:   7,
		Username: "alice",
		Role:     "employee",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(jwtSecret)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := ParseToken(signed); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}
