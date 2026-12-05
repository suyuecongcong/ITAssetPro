package util

import "testing"

// Tests for util.ValidateURL SSRF guard.
//
// The current implementation:
//  1. Rejects localhost / 127.0.0.1 / ::1 / 169.254.169.254 as exact strings
//  2. Resolves host with net.LookupHost and rejects IsLoopback / IsPrivate
//  3. Rejects .internal / .local / .localhost suffixes
//
// These tests pin behavior and document known limitations.

func TestValidateURL_RejectsLocalhostLiteral(t *testing.T) {
	if err := ValidateURL("http://localhost:8080/path"); err == nil {
		t.Fatal("expected localhost to be rejected")
	}
}

func TestValidateURL_RejectsLoopbackIP(t *testing.T) {
	cases := []string{
		"http://127.0.0.1/",
		"http://127.0.0.1:8080/",
		"http://[::1]/",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			if err := ValidateURL(raw); err == nil {
				t.Fatalf("expected %q to be rejected", raw)
			}
		})
	}
}

func TestValidateURL_RejectsMetadataEndpoint(t *testing.T) {
	if err := ValidateURL("http://169.254.169.254/latest/meta-data/"); err == nil {
		t.Fatal("expected cloud metadata endpoint to be rejected")
	}
}

func TestValidateURL_RejectsPrivateIP(t *testing.T) {
	cases := []string{
		"http://10.0.0.1/",
		"http://10.255.255.255/",
		"http://192.168.1.1/",
		"http://172.16.0.1/",
		"http://172.31.255.255/",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			if err := ValidateURL(raw); err == nil {
				t.Fatalf("expected %q to be rejected", raw)
			}
		})
	}
}

func TestValidateURL_RejectsNonHTTP(t *testing.T) {
	cases := []string{
		"file:///etc/passwd",
		"gopher://example.com/",
		"ftp://example.com/",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			if err := ValidateURL(raw); err == nil {
				t.Fatalf("expected %q to be rejected", raw)
			}
		})
	}
}

func TestValidateURL_RejectsInternalDomainSuffix(t *testing.T) {
	cases := []string{
		"http://service.internal/api",
		"http://printer.local/",
		"http://anything.localhost/",
	}
	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			if err := ValidateURL(raw); err == nil {
				t.Fatalf("expected %q to be rejected", raw)
			}
		})
	}
}

func TestValidateURL_AcceptsExternalDomain(t *testing.T) {
	// example.com is a real public domain that resolves to a public IP.
	if err := ValidateURL("https://example.com/"); err != nil {
		t.Fatalf("expected example.com accepted, got %v", err)
	}
}

func TestValidateURL_RejectsEmptyHostname(t *testing.T) {
	if err := ValidateURL("http:///path"); err == nil {
		t.Fatal("expected empty hostname to be rejected")
	}
}

// Note: DNS rebinding attacks are a known limitation of this guard — see
// follow-up issue. We do NOT test rebinding here; instead we assert that
// literal private IPs are rejected which is the lower bound.
func TestValidateURL_RejectsZeroIP(t *testing.T) {
	if err := ValidateURL("http://0.0.0.0/"); err == nil {
		t.Fatal("expected 0.0.0.0 to be rejected")
	}
}
