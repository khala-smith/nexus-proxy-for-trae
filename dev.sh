#!/usr/bin/env bash
set -euo pipefail

APP_NAME="nexus-proxy-for-trae"
PORT="${PORT:-8080}"
CONFIG="${CONFIG:-config.yaml}"
PID_FILE=".pid"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
NC='\033[0m'

log()  { echo -e "${GREEN}[dev]${NC} $*"; }
warn() { echo -e "${YELLOW}[dev]${NC} $*"; }
err()  { echo -e "${RED}[dev]${NC} $*"; }

cleanup() {
    log "Cleaning up..."
    if [ -f "$PID_FILE" ]; then
        local pid
        pid=$(cat "$PID_FILE")
        if kill -0 "$pid" 2>/dev/null; then
            log "Sending SIGTERM to PID $pid"
            kill -TERM "$pid"
            for i in $(seq 1 10); do
                if ! kill -0 "$pid" 2>/dev/null; then
                    log "Process stopped gracefully"
                    break
                fi
                sleep 1
            done
            if kill -0 "$pid" 2>/dev/null; then
                warn "Force killing PID $pid"
                kill -9 "$pid"
            fi
        fi
        rm -f "$PID_FILE"
    fi
    lsof -ti :"$PORT" 2>/dev/null | xargs kill -9 2>/dev/null || true
    log "Cleanup done"
}

trap cleanup EXIT INT TERM

# Build
log "Building $APP_NAME..."
mkdir -p bin
go build -o "./bin/$APP_NAME" ./cmd/proxy/
log "Build successful"

# Clean port
if lsof -ti :"$PORT" >/dev/null 2>&1; then
    warn "Port $PORT in use, killing existing processes..."
    lsof -ti :"$PORT" | xargs kill -9 2>/dev/null || true
    sleep 1
fi

# Start
log "Starting $APP_NAME on port $PORT..."
"./bin/$APP_NAME" -config "$CONFIG" &
echo $! > "$PID_FILE"
log "Started with PID $(cat "$PID_FILE")"

# Wait
wait "$(cat "$PID_FILE")" 2>/dev/null || true
