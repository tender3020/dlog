#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
go build -o dlog .
GOOS=windows GOARCH=amd64 go build -o dlog.exe .
echo "已生成: $(pwd)/dlog  和  $(pwd)/dlog.exe"
