package util

import "testing"

func TestGenerateTokenProducesUniqueParseableTokens(t *testing.T) {
	InitJWT("test-secret")

	first, err := GenerateToken(106, "qa_employee", "employee", 2)
	if err != nil {
		t.Fatalf("generate first token: %v", err)
	}
	second, err := GenerateToken(106, "qa_employee", "employee", 2)
	if err != nil {
		t.Fatalf("generate second token: %v", err)
	}

	if first == second {
		t.Fatal("expected rapidly generated tokens to be different")
	}
	if _, err := ParseToken(first); err != nil {
		t.Fatalf("parse first token: %v", err)
	}
	if _, err := ParseToken(second); err != nil {
		t.Fatalf("parse second token: %v", err)
	}
}
