#!/usr/bin/env bash
# Starts the Go API and the Nuxt dev server together, both with hot reloading:
# - Frontend: Nuxt reloads the browser on changes under frontend/.
# - Backend: Go sources, go.mod/go.sum and .env are polled; on a change the API
#   is rebuilt and restarted. A failed build keeps the running API.
# Polling (rather than file events) also works on a Windows folder mounted into
# a container, where no change events arrive.
#
# Ctrl+C stops both. Settings:
#   PORT           API port (default 8000)
#   FRONTEND_PORT  Nuxt port (default 3000)
#   FRONTEND_HOST  Nuxt bind address (default 127.0.0.1)
#   POLL_SECONDS   backend poll interval (default 1)
# The backend reads everything else from the environment and .env as usual.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

api_port="${PORT:-8000}"
web_port="${FRONTEND_PORT:-3000}"
web_host="${FRONTEND_HOST:-127.0.0.1}"
poll="${POLL_SECONDS:-1}"
build_dir=".tmp/dev"
# Point the Nuxt proxy at the API started here, whatever the container sets.
export VITE_API_PROXY_TARGET="http://127.0.0.1:${api_port}"

fail() {
  echo "dev.sh: $*" >&2
  exit 1
}

for tool in go npm; do
  command -v "$tool" > /dev/null || fail "$tool is not installed or not on PATH"
done
for port in "$api_port" "$web_port"; do
  if (exec 3<> "/dev/tcp/127.0.0.1/${port}") 2> /dev/null; then
    fail "port ${port} is already in use; stop whatever is using it, or set PORT / FRONTEND_PORT"
  fi
done
if [[ ! -x frontend/node_modules/.bin/nuxt ]]; then
  echo "dev.sh: installing frontend dependencies (npm ci)"
  npm --prefix frontend ci
fi

if [[ -t 1 ]]; then
  export FORCE_COLOR=1
  api_label=$'\e[36m[api]\e[0m'
  web_label=$'\e[35m[web]\e[0m'
else
  api_label="[api]"
  web_label="[web]"
fi

label() {
  local line
  while IFS= read -r line; do
    printf '%s %s\n' "$1" "$line"
  done
}

# Changes whenever a backend source file is added, removed or modified.
backend_signature() {
  {
    find backend go.work go.work.sum .env -type f \
      \( \( -name '*.go' ! -name '*_test.go' \) -o -name 'go.mod' -o -name 'go.sum' \
      -o -name 'go.work' -o -name 'go.work.sum' -o -name '.env' \) \
      -printf '%p %T@ %s\n' 2> /dev/null || true
  } | sort | cksum
}

backend() {
  local bin="${build_dir}/divevault" pid="" signature="" current status

  stop_api() {
    if [[ -n "$pid" ]] && kill -0 "$pid" 2> /dev/null; then
      kill -TERM "$pid" 2> /dev/null || true
      wait "$pid" 2> /dev/null || true
    fi
    pid=""
  }
  trap 'stop_api; exit 0' TERM INT

  mkdir -p "$build_dir"
  while :; do
    current="$(backend_signature)"
    if [[ "$current" != "$signature" ]]; then
      signature="$current"
      echo "building..."
      if go build -o "${bin}.next" ./backend/cmd/divevault; then
        stop_api
        mv "${bin}.next" "$bin"
        PORT="$api_port" "$bin" &
        pid=$!
      else
        echo "build failed; fix the error and save again${pid:+ (the previous build keeps running)}"
      fi
    fi
    if [[ -n "$pid" ]] && ! kill -0 "$pid" 2> /dev/null; then
      status=0
      wait "$pid" 2> /dev/null || status=$?
      echo "API exited with status ${status}; it restarts on the next change"
      pid=""
    fi
    sleep "$poll"
  done
}

frontend() {
  cd frontend
  exec node_modules/.bin/nuxt dev --host "$web_host" --port "$web_port"
}

# Each server runs in its own process group so that shutdown reaches every
# child process (go build, the API, Nuxt and its workers).
set -m
(backend 2>&1 | label "$api_label") &
api_group=$!
(frontend 2>&1 | label "$web_label") &
web_group=$!
set +m

stopping=""
shutdown() {
  [[ -n "$stopping" ]] && return
  stopping=1
  set +e # The terminal may be gone already, so output can fail.
  trap - INT TERM HUP
  for group in "$api_group" "$web_group"; do
    kill -TERM -- "-${group}" 2> /dev/null
  done
  printf '\ndev.sh: stopping\n' 2> /dev/null
  wait 2> /dev/null
}
trap shutdown INT TERM HUP EXIT

echo "dev.sh: app http://localhost:${web_port}  API http://localhost:${api_port}  (Ctrl+C stops both)"
# Stop everything as soon as either side exits.
wait -n 2> /dev/null || true
