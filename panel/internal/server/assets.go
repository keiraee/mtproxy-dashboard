// Package server 内嵌静态资源。embed 相对路径必须落在包含本文件的包目录下，
// 所以实际文件放在 web/（本包内），由构建脚本从 ../web 同步——不，这里直接
// 引用仓库顶层 panel/web 不可行（embed 不允许 ".."），因此约定：embed 权威
// 源就是本目录下的 web/，panel/web 目录不存在。
package server

import (
	"embed"
	"io/fs"
)

//go:embed all:web
var webFS embed.FS

// webSub 返回 web 子文件系统。
func webSub() (fs.FS, error) { return fs.Sub(webFS, "web") }
