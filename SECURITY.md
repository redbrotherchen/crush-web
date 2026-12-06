# Security Policy

## Reporting a Vulnerability

请通过 **GitHub Security Advisories** 私下报告漏洞:
仓库页面 → Security → Advisories → Report a vulnerability。

请不要在公开 issue 中披露安全问题。我们会在收到报告后尽快回应(个人维护项目,
预期以天计而非小时计)。

## Scope / 安全模型

crush-web 是 crush server 的 Web 壳,能驱动 AI agent 执行命令——**绑定地址可达
即拥有 agent 控制权**。内置防护:

1. **Basic Auth 默认开启**(全部路由,含静态资源与 SSE);密码为本地随机生成
   (`~/.config/crush-web/password`)或 `CRUSH_WEB_PASSWORD` 环境变量。
   `--no-auth` 仅允许配合回环绑定,并会在启动时打印警告。
2. **绑定检查**:拒绝 `0.0.0.0` / `::` / 空 host,只能绑 localhost 或 Tailscale
   等受信网卡地址。
3. crush server 本身零认证,**必须只绑 `127.0.0.1`**;crush-web 只应作为其
   本机客户端。

部署侧的责任(用户侧):不要把 crush-web 或 crush server 暴露到不受信网络;
密码文件不要提交到版本控制。

## Supported Versions

仅最新 release(semver 0.x)接收安全修复。
