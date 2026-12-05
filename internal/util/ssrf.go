package util

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ValidateURL 校验 URL 是否为安全的公网地址，防止 SSRF
func ValidateURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("无效的URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("仅允许 http/https 协议")
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("主机名不能为空")
	}
	// 禁止回环地址
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return fmt.Errorf("不允许访问本地地址")
	}
	// 禁止云元数据端点
	if host == "169.254.169.254" {
		return fmt.Errorf("不允许访问元数据服务")
	}
	// 解析域名获取IP，检查是否为内网地址
	ips, err := net.LookupHost(host)
	if err != nil {
		return fmt.Errorf("无法解析主机名: %s", host)
	}
	for _, ipStr := range ips {
		ip := net.ParseIP(ipStr)
		if ip == nil {
			continue
		}
		if ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
			return fmt.Errorf("不允许访问内网地址")
		}
	}
	// 禁止常见的内部域名后缀
	lowerHost := strings.ToLower(host)
	if strings.HasSuffix(lowerHost, ".internal") || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".localhost") {
		return fmt.Errorf("不允许访问内部域名")
	}
	return nil
}
