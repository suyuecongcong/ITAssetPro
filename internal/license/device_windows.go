//go:build windows

package license

import (
	"fmt"
	"os/exec"
	"strings"
)

func getSystemDiskSerial() (string, error) {
	cmd := exec.Command("wmic", "diskdrive", "get", "serialnumber")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get disk serial: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 2 {
		return "", fmt.Errorf("no disk serial found")
	}

	serial := strings.TrimSpace(lines[1])
	if serial == "" {
		return "", fmt.Errorf("empty disk serial")
	}

	return serial, nil
}
