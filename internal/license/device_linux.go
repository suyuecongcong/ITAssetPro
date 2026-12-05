//go:build linux

package license

import (
	"fmt"
	"os/exec"
	"strings"
)

func getSystemDiskSerial() (string, error) {
	cmd := exec.Command("lsblk", "-ndo", "SERIAL", "/dev/sda")
	output, err := cmd.Output()
	if err != nil {
		cmd = exec.Command("cat", "/sys/block/sda/device/serial")
		output, err = cmd.Output()
		if err != nil {
			return "", fmt.Errorf("failed to get disk serial: %w", err)
		}
	}

	serial := strings.TrimSpace(string(output))
	if serial == "" {
		return "", fmt.Errorf("empty disk serial")
	}

	return serial, nil
}
