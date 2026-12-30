//go:build dev

package main

import "os"

func init() {
	// Wails v2 的 Windows WebView 使用 wails.localhost 加载开发资源。
	// 仅在开发进程中补充这个本机域名，保留已有的主机名配置。
	const key = "WAILS_DEV_ALLOWED_HOSTS"
	hosts := os.Getenv(key)
	if hosts != "" {
		hosts += ","
	}
	os.Setenv(key, hosts+"wails.localhost")
}
