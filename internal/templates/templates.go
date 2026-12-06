// Package templates 提供嵌入的 HTML 模板文件系统。
//
// FS 递归嵌入本目录(`//go:embed *`,`*` 匹配子目录名即递归嵌入;
// 本工具链不支持 `//go:embed .` 模式),后续 ticket 添加的
// session/、partials/ 等子目录自动包含;模板路径约定相对本 FS 根,
// 如 "workspaces.html"、"session/messages.html"。
package templates

import "embed"

//go:embed *
var FS embed.FS
