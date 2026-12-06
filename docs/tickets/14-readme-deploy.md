# T14 收尾:README、部署脚本、冒烟清单

## 目标

交付文档与部署资产:README(启动/认证/手机访问/故障排查)、Tailscale 部署脚本、全量冒烟清单;SPEC 对齐检查。

## 范围

- `README.md`:项目说明、快速开始(`crush server -H tcp://127.0.0.1:18730` + `go run . --crush-url ... --bind ...`)、认证说明(密码文件位置、`--print-password`)、手机访问(Tailscale + `--bind <tailscale-ip>`)、安全红线(禁止 0.0.0.0、Basic Auth 必需)、常见问题(crush 不可达、SSE 断线、端口占用)
- `scripts/deploy-tailscale.ps1`(Windows)与 `scripts/start.sh`(示意):校验 Tailscale 网卡 IP、以正确 flags 拉起 crush-web;注明崩溃重启策略由用户自选(任务计划程序/systemd 示意)
- `scripts/smoke.md`:全量冒烟清单(SPEC §9 第 4 条),手机浏览器逐项打勾:选 workspace → 开会话 → 看消息流 → 发消息 → 审批 → 取消 → 文件查看 → 断线恢复
- 收尾质量门控:全仓 `go build`/`go vet`/`go test` 绿;SPEC 与最终实现偏差记录(如有)回写 SPEC「变更记录」或本 ticket 完成说明
- 检查 docs/tickets/ 与 docs/SPEC.md 一致(编号/依赖/路由契约)

## 不做

- 系统服务安装、自动更新、多平台打包

## 前置依赖

T01-T13 全部合并

## 涉及文件(独占)

- `README.md`
- `scripts/deploy-tailscale.ps1`、`scripts/start.sh`、`scripts/smoke.md`

## 实现要点

- README 中的命令必须真实可执行(本机 Windows 路径与工具链,SPEC §8)
- 冒烟清单每一项标注「P0 必验 / P1 必验」与对应 ticket 编号
- 密码首次获取:`--print-password` 或读密码文件,README 写清楚

## 验收标准

1. README 按步骤从零启动成功(新建用户机器可复现)
2. 部署脚本在 Tailscale 环境下可拉起并访问(本机冒烟:绑定 Tailscale IP 成功)
3. smoke.md 全部 P0 项在手机浏览器验证通过(需用户参与,记录结果)
4. `go build ./...`、`go vet ./...`、`go test ./...` 全绿

## 测试要求

- 无单测;验收为文档准确性与冒烟执行记录
