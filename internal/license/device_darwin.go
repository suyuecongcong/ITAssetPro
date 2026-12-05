//go:build darwin

package license

import (
	"fmt"
	"os/exec"
	"strings"
)

func getSystemDiskSerial() (string, error) {
	// 尝试使用 system_profiler 获取硬盘序列号
	cmd := exec.Command("system_profiler", "SPNVMeDataType", "-xml")
	output, err := cmd.Output()
	if err == nil && len(output) > 0 {
		// 简单解析：查找序列号标签后的内容
		outStr := string(output)
		if idx := strings.Index(outStr, "<key>serial_number</key>"); idx != -1 {
			start := strings.Index(outStr[idx:], "<string>")
			if start != -1 {
				start += 8
				end := strings.Index(outStr[idx+start:], "</string>")
				if end != -1 {
					serial := strings.TrimSpace(outStr[idx+start : idx+start+end])
					if serial != "" && serial != "0" {
						return serial, nil
					}
				}
			}
		}
	}

	// 备选：使用 diskutil 获取磁盘标识
	cmd = exec.Command("diskutil", "info", "disk0")
	output, err = cmd.Output()
	if err == nil {
		lines := strings.Split(string(output), "\n")
		for _, line := range lines {
			if strings.Contains(line, "Device Identifier") || strings.Contains(line, "Device / Media Name") {
				parts := strings.Split(line, ":")
				if len(parts) == 2 {
					val := strings.TrimSpace(parts[1])
					if val != "" {
						return val, nil
					}
				}
			}
		}
	}

	// 最后备选：使用 IOKit 获取 IOPlatformUUID
	cmd = exec.Command("ioreg", "-rd1", "-c", "IOPlatformExpertDevice")
	output, err = cmd.Output()
	if err == nil {
		lines := strings.Split(string(output), "\n")
		for _, line := range lines {
			if strings.Contains(line, "IOPlatformUUID") {
				parts := strings.Split(line, "\"")
				if len(parts) >= 4 {
					return parts[3], nil
				}
			}
		}
	}

	return "", fmt.Errorf("failed to get disk serial on macOS")
}
