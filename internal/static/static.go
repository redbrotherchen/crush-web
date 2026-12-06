// Package static 提供嵌入的静态资源文件系统(htmx、CSS)。
// 本工具链不支持 `//go:embed .`,用 `*` 递归嵌入(含本 .go 文件,无害)。
package static

import "embed"

//go:embed *
var FS embed.FS
