#!/usr/bin/env bash
set -euo pipefail

# config
COMMIT=$(git rev-parse HEAD)
BUILD_DATE=$(date +'%d-%B-%Y/%T')
PKG="github.com/rogierlommers/greedy/internal/common"
LDFLAGS="-s -w -X ${PKG}.CommitHash=${COMMIT} -X ${PKG}.BuildDate=${BUILD_DATE}"

# start build; static files are embedded with go:embed
mkdir -p ./bin
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "${LDFLAGS}" -o ./bin/greedy .
