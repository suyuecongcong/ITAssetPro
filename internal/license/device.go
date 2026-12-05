package license

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
)

// GenerateDeviceCode 生成当前设备的设备码
func GenerateDeviceCode() (string, error) {
	mac, err := getPhysicalMAC()
	if err != nil {
		return "", fmt.Errorf("failed to get MAC: %w", err)
	}

	diskSerial, err := getSystemDiskSerial()
	if err != nil {
		diskSerial = "unknown"
	}

	raw := mac + "|" + diskSerial
	hash := sha256.Sum256([]byte(raw))
	encoded := base64.RawURLEncoding.EncodeToString(hash[:16])

	return "DEV-" + encoded, nil
}

// getPhysicalMAC 获取第一个物理网卡的 MAC 地址
func getPhysicalMAC() (string, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}

	for _, iface := range interfaces {
		if IsVirtualInterface(iface.Name) {
			continue
		}
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if len(iface.HardwareAddr) == 0 {
			continue
		}

		return iface.HardwareAddr.String(), nil
	}

	return "", fmt.Errorf("no physical network interface found")
}

// IsVirtualInterface 判断是否为虚拟网卡
func IsVirtualInterface(name string) bool {
	n := strings.ToLower(name)
	virtualPrefixes := []string{"lo", "docker", "veth", "br-", "virbr", "vmnet", "vnic"}
	virtualContains := []string{"vmware", "virtualbox", "hyper-v", "virtual", "loopback"}

	for _, prefix := range virtualPrefixes {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	for _, substr := range virtualContains {
		if strings.Contains(n, substr) {
			return true
		}
	}
	return false
}
