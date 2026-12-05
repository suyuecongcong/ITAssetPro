package license_test

import (
	"strings"
	"testing"

	"ITAssetPro/internal/license"
)

func TestGenerateDeviceCode_Format(t *testing.T) {
	code, err := license.GenerateDeviceCode()
	if err != nil {
		t.Fatalf("GenerateDeviceCode failed: %v", err)
	}

	if !strings.HasPrefix(code, "DEV-") {
		t.Errorf("expected DEV- prefix, got %s", code)
	}

	if len(code) < 14 {
		t.Errorf("device code too short: %s", code)
	}

	t.Logf("Device code: %s", code)
}

func TestGenerateDeviceCode_Stable(t *testing.T) {
	code1, err := license.GenerateDeviceCode()
	if err != nil {
		t.Fatal(err)
	}
	code2, err := license.GenerateDeviceCode()
	if err != nil {
		t.Fatal(err)
	}

	if code1 != code2 {
		t.Errorf("device code not stable: %s != %s", code1, code2)
	}
}

func TestFilterVirtualInterfaces(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{"lo", true},
		{"docker0", true},
		{"veth1234", true},
		{"br-1234", true},
		{"VMware Virtual Ethernet Adapter", true},
		{"Hyper-V Virtual Ethernet Adapter", true},
		{"Wi-Fi (Intel)", false},
		{"Ethernet (Realtek)", false},
		{"以太网", false},
	}

	for _, tt := range tests {
		result := license.IsVirtualInterface(tt.name)
		if result != tt.expected {
			t.Errorf("IsVirtualInterface(%q) = %v, expected %v", tt.name, result, tt.expected)
		}
	}
}

func TestIsVirtualInterface_EmptyString(t *testing.T) {
	result := license.IsVirtualInterface("")
	if result {
		t.Error("empty string should not be a virtual interface")
	}
}

func TestIsVirtualInterface_CaseInsensitive(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{"Docker0", true},
		{"VMware Adapter", true},
		{"Hyper-V Virtual", true},
		{"VETH5678", true},
		{"LO", true},
	}

	for _, tt := range tests {
		result := license.IsVirtualInterface(tt.name)
		if result != tt.expected {
			t.Errorf("IsVirtualInterface(%q) = %v, expected %v", tt.name, result, tt.expected)
		}
	}
}

func TestIsVirtualInterface_NormalInterfaces(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{"eth0", false},
		{"en0", false},
		{"wlan0", false},
		{"enp3s0", false},
	}

	for _, tt := range tests {
		result := license.IsVirtualInterface(tt.name)
		if result != tt.expected {
			t.Errorf("IsVirtualInterface(%q) = %v, expected %v", tt.name, result, tt.expected)
		}
	}
}
