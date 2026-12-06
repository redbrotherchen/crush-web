# Third-Party Notices

crush-web 依赖与再分发以下第三方组件,致谢并按各自许可使用。

## Go 依赖

| 组件 | 版本 | 许可 | 用途 |
|------|------|------|------|
| [goldmark](https://github.com/yuin/goldmark) | v1.8.5 | MIT | Markdown 渲染(消息流) |

## 前端静态资源(vendored)

| 组件 | 许可 | 说明 |
|------|------|------|
| [htmx](https://htmx.org)(`internal/static/htmx.min.js`) | BSD Zero Clause (BSD-0,2024-01 起) | 唯一前端 JS;BSD-0 无保留义务,此处注明来源 |

## 字体(vendored,`internal/static/fonts/`)

| 字体 | 许可 | 许可文本 |
|------|------|----------|
| IBM Plex Mono(400/500/600 woff2) | SIL Open Font License 1.1 | `internal/static/fonts/OFL-IBMPlexMono.txt` |
| Fraunces(variable woff2) | SIL Open Font License 1.1 | `internal/static/fonts/OFL-Fraunces.txt` |

IBM Plex Mono © 2017 IBM Corp.,Reserved Font Name "Plex"。
Fraunces © 2018 The Fraunces Project Authors。

## 运行时依赖(不再分发)

- [Crush](https://github.com/charmbracelet/crush):crush-web 是其 HTTP API 的第三方客户端,
  运行时需要用户自行安装 crush 二进制;crush 本身许可为 FSL-1.1-MIT(两年后转 MIT),
  crush-web 不包含、不链接 crush 代码。
