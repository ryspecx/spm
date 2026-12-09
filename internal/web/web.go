// Package web 提供前端构建产物的嵌入访问。
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var content embed.FS

// Dist 返回嵌入的前端静态资源文件系统。
func Dist() (fs.FS, error) {
	return fs.Sub(content, "dist")
}
