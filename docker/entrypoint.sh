#!/bin/sh
# Dunlin 容器入口：未显式设置 DUNLIN_LISTEN_ADDR 时监听所有网卡。
# 后端自己的默认监听地址仍是 127.0.0.1:8080，仅在容器外需要显式覆盖。
set -eu

if [ -z "${DUNLIN_LISTEN_ADDR:-}" ]; then
    export DUNLIN_LISTEN_ADDR="0.0.0.0:${PORT:-8080}"
fi

exec /usr/local/bin/dunlin "$@"
