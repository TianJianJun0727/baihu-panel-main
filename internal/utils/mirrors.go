package utils

import (
	"strings"
)

const (
	// DefaultBrowserUA 标准通用 Chrome 浏览器 User-Agent，防止被 CDN / WAF / 代理节点以爬虫策略拦截
	DefaultBrowserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
)

// 统一代理与镜像节点前缀
var (
	// DefaultGHProxyPrefix 默认推荐的高可用 ghproxy 代理前缀
	DefaultGHProxyPrefix = "https://gh-proxy.com/"
	// DefaultMirrorPrefix 默认镜像代理前缀
	DefaultMirrorPrefix = "https://mirror.ghproxy.com/"

	// GHProxyEndpoints 全局代理候选前缀列表（按可用性与速度排序，gh-proxy.com 默认首选）
	GHProxyEndpoints = []string{
		"https://gh-proxy.com/",
		"https://ghfast.top/",
		"https://ghproxy.net/",
		"https://mirror.ghproxy.com/",
		"https://ghp.ci/",
	}
)

// BuildProxyURL 根据代理类型为指定 URL 注入代理前缀，避免硬编码零散定义
func BuildProxyURL(rawURL string, proxyType string, customProxy string) string {
	cleanURL := strings.TrimSpace(rawURL)
	if cleanURL == "" || proxyType == "" || proxyType == "none" {
		return cleanURL
	}

	// 容错：如果 URL 已经包含明显的代理前缀，则跳过注入
	if strings.Contains(cleanURL, "ghproxy") ||
		strings.Contains(cleanURL, "ghfast.top") ||
		strings.Contains(cleanURL, "ghp.ci") ||
		strings.Contains(cleanURL, "googo.win") ||
		(proxyType == "custom" && customProxy != "" && strings.HasPrefix(cleanURL, customProxy)) {
		return cleanURL
	}

	base := ""
	switch proxyType {
	case "ghproxy":
		base = DefaultGHProxyPrefix
	case "mirror":
		base = DefaultMirrorPrefix
	case "custom":
		if customProxy != "" {
			base = strings.TrimRight(customProxy, "/") + "/"
		}
	default:
		if strings.HasPrefix(proxyType, "http://") || strings.HasPrefix(proxyType, "https://") {
			base = strings.TrimRight(proxyType, "/") + "/"
		}
	}

	if base != "" && strings.HasPrefix(cleanURL, "http") && !strings.HasPrefix(cleanURL, base) {
		return base + cleanURL
	}
	return cleanURL
}
