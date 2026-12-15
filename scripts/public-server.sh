#!/bin/bash
# Serve the app publicly through a Cloudflare tunnel, in the background,
# detached from the terminal (or editor session) that started it, so closing
# that terminal does not stop it. While it runs, the Mac is kept awake
# (caffeinate).
#
#   scripts/public-server.sh start              build the backend, start everything, print the public URL
#   scripts/public-server.sh status             what is running, and the public URL
#   scripts/public-server.sh restart backend    rebuild and restart only the backend (the URL stays the same)
#   scripts/public-server.sh restart frontend   restart only the frontend (the URL stays the same)
#   scripts/public-server.sh stop               stop it (the database container keeps running)
#   scripts/public-server.sh logs               follow the logs
#
# Notes:
# - Each part (backend, frontend, tunnel, caffeinate) is watched and restarted
#   on its own. The tunnel is never restarted because another part stopped,
#   so restarting or crashing the backend or frontend keeps the public URL.
# - A quick tunnel (*.trycloudflare.com, the default) gets a new random URL
#   only when the tunnel itself restarts: `stop`/`start`, a reboot, cloudflared
#   crashing, or Cloudflare deleting it after a long network outage.
# - A fixed address that survives even that: with TUNNEL_NAME and PUBLIC_URL
#   in .env (a named tunnel made with `cloudflared tunnel create`, and its
#   address on your domain), it is always served there.
# - It does not survive a reboot or logout, and is not started at login: run
#   `start` again.
# - The frontend runs in dev mode (`next dev`), like `yarn dev`.
# - Logs, pids, the backend binary and the current URL live in .run/ (git-ignored).
# - Why not launchd: macOS does not let launchd jobs read ~/Downloads, where
#   this project lives. A process started from a terminal keeps the
#   terminal's access.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
RUN="$ROOT/.run"
PID_FILE="$RUN/supervisor.pid"
URL_FILE="$RUN/url"
STOP_FILE="$RUN/stopping"
PARTS="backend frontend tunnel caffeinate"

log() { echo "$(date '+%F %T') $*"; }

is_running() {
  [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null
}

port_in_use() { lsof -nP -iTCP:"$1" -sTCP:LISTEN -t >/dev/null 2>&1; }

# Kill a process and all its descendants (next dev and yarn spawn children).
kill_tree() {
  [ -n "${1:-}" ] || return 0
  local child
  for child in $(pgrep -P "$1" 2>/dev/null); do kill_tree "$child"; done
  kill "$1" 2>/dev/null || true
}

# Each part's pid is kept in .run/<part>.pid, so `restart` and `status` can find it.
pid_of() { cat "$RUN/$1.pid" 2>/dev/null || true; }
alive() {
  local pid
  pid=$(pid_of "$1")
  [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null
}

ensure_db() {
  if ! docker info >/dev/null 2>&1; then
    log "starting Rancher Desktop"
    open -a "Rancher Desktop"
    for _ in $(seq 1 60); do docker info >/dev/null 2>&1 && break; sleep 3; done
  fi
  docker compose up -d --wait
}

start_backend() {
  ensure_db
  "$RUN/server" >>"$RUN/backend.log" 2>&1 &
  echo $! >"$RUN/backend.pid"
}

start_frontend() {
  (cd "$ROOT/frontend" && exec ./node_modules/.bin/next dev -p 3001) >>"$RUN/frontend.log" 2>&1 &
  echo $! >"$RUN/frontend.pid"
}

start_tunnel() {
  : >"$URL_FILE"
  if [ -n "${TUNNEL_NAME:-}" ]; then
    cloudflared tunnel --no-autoupdate run --url http://localhost:3001 "$TUNNEL_NAME" >"$RUN/tunnel.log" 2>&1 &
  else
    cloudflared tunnel --no-autoupdate --url http://localhost:3001 >"$RUN/tunnel.log" 2>&1 &
  fi
  echo $! >"$RUN/tunnel.pid"
}

start_caffeinate() {
  # -w: also ends by itself if the supervisor goes away.
  caffeinate -dims -w $$ &
  echo $! >"$RUN/caffeinate.pid"
}

# Start a part if it isn't running, at most once every 15s, so a part that
# keeps crashing doesn't spin.
keep_up() {
  local part=$1 next_var="next_start_$1" now
  alive "$part" && return 0
  now=$(date +%s)
  [ "$now" -lt "${!next_var:-0}" ] && return 0
  eval "$next_var=$((now + 15))"
  log "starting $part"
  "start_$part" || log "$part failed to start"
}

# Record the tunnel's public URL once it has one.
record_url() {
  [ -s "$URL_FILE" ] && return 0
  alive tunnel || return 0
  local url=""
  if [ -n "${TUNNEL_NAME:-}" ]; then
    # A named tunnel's address is fixed: it's up once connected
    grep -q 'Registered tunnel connection' "$RUN/tunnel.log" && url=$PUBLIC_URL
  else
    url=$(grep -oE 'https://[a-z0-9-]+\.trycloudflare\.com' "$RUN/tunnel.log" | head -1 || true)
  fi
  if [ -n "$url" ]; then
    echo "$url" >"$URL_FILE"
    log "public URL: $url"
  fi
}

cleanup() {
  local part
  for part in $PARTS; do
    kill_tree "$(pid_of "$part")"
    rm -f "$RUN/$part.pid"
  done
}

# Runs detached: keeps every part up until `stop` is called.
supervise() {
  export PATH="$HOME/.rd/bin:$HOME/.nodebrew/current/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
  cd "$ROOT"
  set -a
  . ./.env
  set +a
  export DATABASE_URL="postgres://ticket_timeline:${POSTGRES_PASSWORD}@localhost:5432/ticket_timeline?sslmode=disable"
  export COOKIE_SECURE=true # the tunnel serves the site over HTTPS
  if [ -n "${TUNNEL_NAME:-}" ] && [ -z "${PUBLIC_URL:-}" ]; then
    log "TUNNEL_NAME is set in .env but PUBLIC_URL isn't: add the tunnel's address, e.g. PUBLIC_URL=https://timeline.example.com"
    exit 1
  fi

  trap cleanup EXIT
  trap 'exit 0' TERM INT HUP
  log "supervisor started"

  local part
  while [ ! -f "$STOP_FILE" ]; do
    # After a long network outage Cloudflare deletes a quick tunnel, and
    # cloudflared keeps retrying it forever instead of exiting: restart the
    # tunnel, which gets a new one (and URL).
    if [ -z "${TUNNEL_NAME:-}" ] && alive tunnel && grep -q 'Tunnel not found' "$RUN/tunnel.log"; then
      log "Cloudflare deleted the tunnel: restarting it (the URL will change)"
      kill_tree "$(pid_of tunnel)"
      sleep 1
    fi
    for part in $PARTS; do keep_up "$part"; done
    record_url
    sleep 5
  done
}

start() {
  mkdir -p "$RUN"
  if is_running; then
    echo "Already running."
    status
    return
  fi
  for p in 3001 8000; do
    if port_in_use "$p"; then
      echo "Port $p is already in use. Stop the server using it first." >&2
      exit 1
    fi
  done

  echo "Building the backend..."
  (cd "$ROOT" && go build -o "$RUN/server" ./cmd/server)

  rm -f "$URL_FILE" "$STOP_FILE"
  # New session (setsid), so it is not tied to this terminal and survives it closing.
  nohup perl -MPOSIX -e 'POSIX::setsid() or die "setsid: $!"; exec @ARGV' \
    /bin/bash "$ROOT/scripts/public-server.sh" supervise >>"$RUN/supervisor.log" 2>&1 </dev/null &
  echo $! >"$PID_FILE"

  echo "Starting (database, backend, frontend, tunnel)..."
  local url=""
  for _ in $(seq 1 120); do
    url=$(cat "$URL_FILE" 2>/dev/null || true)
    [ -n "$url" ] && break
    is_running || break
    sleep 2
  done
  if [ -z "$url" ]; then
    echo "No public URL yet. Check: scripts/public-server.sh logs" >&2
    exit 1
  fi
  echo "Waiting for $url to answer (a new address can take a minute)..."
  for _ in $(seq 1 40); do
    [ "$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$url/")" = 200 ] && break
    sleep 3
  done
  status
}

# Restart one part without touching the tunnel, so the public URL stays.
restart() {
  local part=${1:-} port old
  case "$part" in
    backend) port=8000 ;;
    frontend) port=3001 ;;
    *)
      echo "usage: $0 restart backend|frontend" >&2
      exit 2
      ;;
  esac
  if ! is_running; then
    echo "Not running. Use: $0 start" >&2
    exit 1
  fi
  if [ "$part" = backend ]; then
    echo "Building the backend..."
    # Build to a new file and move it into place: overwriting the running
    # binary in place can get it killed by macOS.
    (cd "$ROOT" && go build -o "$RUN/server.new" ./cmd/server)
    mv -f "$RUN/server.new" "$RUN/server"
  fi
  old=$(pid_of "$part")
  echo "Restarting the $part..."
  kill_tree "$old"
  for _ in $(seq 1 60); do
    if alive "$part" && [ "$(pid_of "$part")" != "$old" ] && port_in_use "$port"; then
      echo "The $part is back up."
      status
      return
    fi
    sleep 2
  done
  echo "The $part hasn't come back up yet. Check: $0 logs" >&2
  exit 1
}

stop() {
  if ! is_running; then
    echo "Not running."
    rm -f "$PID_FILE" "$URL_FILE"
    return
  fi
  local pid
  pid=$(cat "$PID_FILE")
  touch "$STOP_FILE"
  # The supervisor leads its own process group: stop everything in it.
  kill -TERM -- "-$pid" 2>/dev/null || kill_tree "$pid"
  for _ in $(seq 1 20); do kill -0 "$pid" 2>/dev/null || break; sleep 0.5; done
  kill -KILL -- "-$pid" 2>/dev/null || true
  rm -f "$PID_FILE" "$URL_FILE" "$STOP_FILE"
  echo "Stopped. (The database container is still running; 'docker compose stop' stops it.)"
}

status() {
  if ! is_running; then
    echo "Not running."
    return
  fi
  local part
  for part in $PARTS; do
    if alive "$part"; then echo "  $part: running"; else echo "  $part: down (restarting)"; fi
  done
  local url
  url=$(cat "$URL_FILE" 2>/dev/null || true)
  if [ -z "$url" ]; then
    echo "Running, but the tunnel has no URL yet (starting or restarting)."
    return
  fi
  echo "Running: $url (HTTP $(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$url/"))"
}

logs() {
  tail -n 20 -F "$RUN/supervisor.log" "$RUN/backend.log" "$RUN/frontend.log" "$RUN/tunnel.log"
}

case "${1:-}" in
  start) start ;;
  stop) stop ;;
  status) status ;;
  restart) restart "${2:-}" ;;
  logs) logs ;;
  supervise) supervise ;;
  *)
    echo "usage: $0 start|stop|status|restart backend|restart frontend|logs" >&2
    exit 2
    ;;
esac
