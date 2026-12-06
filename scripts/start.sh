#!/usr/bin/env bash
# start.sh —— crush-web 本机开发一键起(Git Bash 示意脚本)
#
# 干两件事:
#   1) crush server 若未启动,则后台拉起(crush server -H tcp://127.0.0.1:18730)
#   2) crush-web 构建(如无 exe)并后台运行
#
# 用法:
#   ./scripts/start.sh                     # 默认绑 127.0.0.1:8080(仅本机)
#   ./scripts/start.sh 100.101.102.103     # 绑 Tailscale IP(手机可访问)
#   ./scripts/start.sh 100.101.102.103 8081
#
# 说明:
#   - 后台进程会随本 shell 退出?不会——用了 nohup,进程继续跑。
#     想停:taskkill //PID <pid>(Git Bash 下双斜杠)或任务管理器结束 crush-web。
#   - 这只是开发示意;常驻/崩溃重启请用任务计划程序或 nssm
#     (参见 scripts/deploy-tailscale.ps1 头注释)。
set -euo pipefail

# ---------- 可调参数 ----------
CRUSH_URL="http://127.0.0.1:18730"
BIND_IP="${1:-127.0.0.1}"
PORT="${2:-8080}"
BIND="${BIND_IP}:${PORT}"

# crush 二进制:默认用 PATH 中的 crush,可用环境变量 CRUSH_BIN 覆盖(如全路径)
CRUSH_BIN="${CRUSH_BIN:-crush}"
if ! command -v "$CRUSH_BIN" >/dev/null 2>&1; then
  echo "ERROR: 未找到 crush 命令。请安装 crush(charm.land)并加入 PATH," >&2
  echo "       或导出 CRUSH_BIN 指向 crush 可执行文件全路径。" >&2
  exit 1
fi

# Go 工具链:默认用 PATH 中的 go,可用环境变量 GO 覆盖(如本机钉死工具链)
GO="${GO:-go}"
if ! command -v "$GO" >/dev/null 2>&1; then
  echo "ERROR: 未找到 go 命令。请安装 Go 1.26+,或导出 GO 指向 go 可执行文件全路径。" >&2
  exit 1
fi

LOG_DIR="$(cd "$(dirname "$0")/.." && pwd)/logs"
mkdir -p "$LOG_DIR"

# ---------- 1) crush server:未起则后台拉起 ----------
echo "==> 检查 crush server ($CRUSH_URL/v1/health)..."
if curl -sf -o /dev/null --max-time 3 "$CRUSH_URL/v1/health"; then
  echo "    crush server 已在运行"
else
  echo "    crush server 未运行,后台启动:"
  echo "    $CRUSH_BIN server -H tcp://127.0.0.1:18730"
  nohup "$CRUSH_BIN" server -H tcp://127.0.0.1:18730 >"$LOG_DIR/crush-server.log" 2>&1 &
  # 等它就绪(最多 15 秒)
  for i in $(seq 1 30); do
    if curl -sf -o /dev/null --max-time 2 "$CRUSH_URL/v1/health"; then
      echo "    crush server 就绪"
      break
    fi
    [ "$i" = 30 ] && { echo "    ERROR: crush server 15s 内未就绪,看 $LOG_DIR/crush-server.log" >&2; exit 1; }
    sleep 0.5
  done
fi

# ---------- 2) 构建(无 exe 才构建;要强制重建先删 exe 或手动 build) ----------
EXE="$(cd "$(dirname "$0")/.." && pwd)/crush-web.exe"
if [ ! -f "$EXE" ]; then
  echo "==> 未找到 crush-web.exe,构建中..."
  (cd "$(dirname "$0")/.." && "$GO" build -o crush-web.exe .)
  echo "    构建完成"
fi

# ---------- 3) 后台运行 crush-web ----------
echo "==> 启动 crush-web: --bind $BIND --crush-url $CRUSH_URL"
nohup "$EXE" --bind "$BIND" --crush-url "$CRUSH_URL" >"$LOG_DIR/crush-web.out.log" 2>"$LOG_DIR/crush-web.err.log" &
APP_PID=$!
echo "    pid=$APP_PID,日志: $LOG_DIR/crush-web.*.log"

# 等端口响应:401(要认证)或 200 都算起来了
for i in $(seq 1 20); do
  CODE=$(curl -s -o /dev/null -w "%{http_code}" --max-time 2 "http://${BIND}/healthz" || true)
  if [ "$CODE" = 200 ] || [ "$CODE" = 401 ]; then
    echo "    crush-web 已就绪"
    break
  fi
  [ "$i" = 20 ] && { echo "    ERROR: crush-web 10s 内未响应,看 $LOG_DIR/crush-web.err.log" >&2; exit 1; }
  sleep 0.5
done

# ---------- 4) 访问信息 ----------
echo ""
echo "访问地址: http://${BIND}  (Basic Auth;密码见 ~/.config/crush-web/password,"
echo "          用户名任意,浏览器会弹登录框)"
echo ""
echo "安全提示: 鉴权默认开启;绑定检查拒绝 0.0.0.0,只绑 localhost 或 Tailscale IP"
echo "          (详见 README「安全说明」)"
