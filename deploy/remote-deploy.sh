#!/usr/bin/env bash
# Runs on the deployment host. The CI workflow uploads the new binary and this
# script to $APP_DIR, then invokes this script over SSH.
#
# Environment:
#   APP_DIR  installation directory (default: $HOME/labborrow)
#   ADDR     listen address (default: :8080)
#   DB_PATH  SQLite path (default: $APP_DIR/data/labborrow.db)
#   RELEASE  optional release identifier recorded next to the PID file

set -euo pipefail

APP_DIR="${APP_DIR:-$HOME/labborrow}"
ADDR="${ADDR:-:8080}"
DB_PATH="${DB_PATH:-$APP_DIR/data/labborrow.db}"
RELEASE="${RELEASE:-unknown}"

BIN_DIR="$APP_DIR/bin"
BIN="$BIN_DIR/labborrow"
NEW_BIN="$BIN_DIR/labborrow.new"
PREV_BIN="$BIN_DIR/labborrow.previous"
PID_FILE="$APP_DIR/labborrow.pid"
LOG_DIR="$APP_DIR/logs"
LOG_FILE="$LOG_DIR/server.log"
LOCK_FILE="$APP_DIR/.deploy.lock"
RELEASE_FILE="$APP_DIR/RELEASE"

PORT="${ADDR##*:}"
HEALTH_URL="http://127.0.0.1:${PORT}/"

log() {
  printf '[deploy] %s\n' "$*"
}

fail() {
  printf '[deploy] ERROR: %s\n' "$*" >&2
  exit 1
}

umask 077
mkdir -p "$BIN_DIR" "$APP_DIR/data" "$LOG_DIR"
chmod 700 "$APP_DIR" "$APP_DIR/data" "$LOG_DIR"

[[ -f "$NEW_BIN" ]] || fail "uploaded binary not found at $NEW_BIN"
chmod 755 "$NEW_BIN"

# Serialise concurrent deploys. The lock file lives on the same persistent
# directory and the file descriptor is closed automatically on exit.
exec 9>"$LOCK_FILE"
flock -n 9 || fail "another deployment is already running"

# Give the server a moment to flush its on-disk state before replacing files.
stop_previous() {
  [[ -f "$PID_FILE" ]] || return 0

  local pid exe
  pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  if [[ ! "$pid" =~ ^[0-9]+$ ]]; then
    rm -f "$PID_FILE"
    return 0
  fi
  if ! kill -0 "$pid" 2>/dev/null; then
    rm -f "$PID_FILE"
    return 0
  fi

  exe="$(readlink -f "/proc/$pid/exe" 2>/dev/null || true)"
  if [[ "$exe" != "$BIN" ]]; then
    fail "PID $pid is not the expected LabBorrow binary (running: ${exe:-unknown}); refusing to stop it"
  fi

  log "stopping previous process PID $pid"
  kill -TERM "$pid"
  for _ in $(seq 1 30); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.5
  done
  if kill -0 "$pid" 2>/dev/null; then
    fail "PID $pid did not stop after 15 seconds"
  fi
  rm -f "$PID_FILE"
}

start_binary() {
  local binary="$1"
  cd "$APP_DIR"
  # Close the flock descriptor in the long-running server; otherwise the
  # server inherits the deployment lock and blocks every later deploy.
  nohup env ADDR="$ADDR" DB_PATH="$DB_PATH" "$binary" >>"$LOG_FILE" 2>&1 </dev/null 9>&- &
  APP_PID=$!
  printf '%s\n' "$APP_PID" >"$PID_FILE"
  log "started PID $APP_PID from $binary"
}

wait_healthy() {
  local attempts="${1:-40}"
  for _ in $(seq 1 "$attempts"); do
    kill -0 "$APP_PID" 2>/dev/null || return 1
    if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  return 1
}

stop_app_pid() {
  kill -TERM "$APP_PID" 2>/dev/null || true
  for _ in $(seq 1 20); do
    kill -0 "$APP_PID" 2>/dev/null || return 0
    sleep 0.25
  done
}

stop_previous

if [[ -x "$BIN" ]]; then
  cp -p "$BIN" "$PREV_BIN"
fi
mv -f "$NEW_BIN" "$BIN"
chmod 755 "$BIN"
printf '%s\n' "$RELEASE" >"$RELEASE_FILE"

# Keep a single historical log so it cannot grow without bound on this host.
if [[ -f "$LOG_FILE" ]] && [[ "$(stat -c '%s' "$LOG_FILE")" -gt 10485760 ]]; then
  mv -f "$LOG_FILE" "$LOG_FILE.1"
fi

printf '\n===== deploy %s at %s =====\n' "$RELEASE" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" >>"$LOG_FILE"
start_binary "$BIN"

if wait_healthy 40; then
  log "healthy at $HEALTH_URL"
  log "release: $RELEASE"
  exit 0
fi

log "health check failed; collecting log tail"
tail -n 60 "$LOG_FILE" >&2 || true

# Attempt a rollback to the previous binary if this was not the first deploy.
stop_app_pid
if [[ -x "$PREV_BIN" ]]; then
  log "rolling back to previous binary"
  cp -p "$PREV_BIN" "$BIN"
  printf '%s\n' "rollback-$(date -u '+%Y%m%dT%H%M%SZ')" >"$RELEASE_FILE"
  start_binary "$BIN"
  if wait_healthy 20; then
    log "rollback is healthy"
  else
    log "rollback did not become healthy; check $LOG_FILE"
  fi
fi
exit 1
