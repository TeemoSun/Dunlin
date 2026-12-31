#!/bin/sh
# 请求正在监听的 DUNLIN_LISTEN_ADDR（或入口脚本推导的 0.0.0.0:$PORT）上的 /healthz。
# 200 时退出 0；数据库不可用时 /healthz 返回 503，wget 以非 0 退出。
set -eu

addr="${DUNLIN_LISTEN_ADDR:-0.0.0.0:${PORT:-8080}}"
port="${addr##*:}"
host="${addr%:*}"

# 监听所有网卡的地址：容器内从回环地址探测。
case "$host" in
    "" | 0.0.0.0 | "::" | "[::]") host=127.0.0.1 ;;
esac

# 去掉 IPv6 方括号，再按需加回，保证 URL 合法。
case "$host" in
    \[*\]) host="${host#\[}"; host="${host%\]}" ;;
esac
case "$host" in
    *:*) host="[${host}]" ;;
esac

wget -q -T 4 -O /dev/null "http://${host}:${port}/healthz"
