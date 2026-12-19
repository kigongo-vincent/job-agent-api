#!/bin/bash
# Puts a new image live on the server. The workflow in .github/workflows runs it
# over SSH:
#
#   deploy.sh <name> <image:tag> <env file>
#
# The database is migrated first, and the old API comes back if the new one
# doesn't answer. The env file is deleted at the end.
set -euo pipefail
NAME=$1 IMAGE=$2 RAW=$3
ENVS=$(mktemp)
trap 'rm -f "$RAW" "$ENVS"; docker logout >/dev/null 2>&1 || true' EXIT

# Docker keeps quotes as part of a value, so take off the ones around it.
tr -d '\r' < "$RAW" | sed -E "s/^([A-Za-z_][A-Za-z0-9_]*)=\"(.*)\"[[:space:]]*$/\1=\2/; s/^([A-Za-z_][A-Za-z0-9_]*)='(.*)'[[:space:]]*$/\1=\2/" > "$ENVS"
value() { sed -n "s/^$1=//p" "$ENVS" | tail -1; }

for key in APP_KEY APP_URL FRONTEND_URL ADMIN_PASSWORD; do
  [ -n "$(value $key)" ] || { echo "ERROR: $key is missing from the ENV_FILE secret."; exit 1; }
done
for key in APP_URL FRONTEND_URL GOOGLE_REDIRECT_URI; do
  case "$(value $key)" in *localhost*|*127.0.0.1*) echo "ERROR: $key in the ENV_FILE secret still points at localhost."; exit 1;; esac
done
[ -n "$(value DB_HOST)$(value DATABASE_URL)" ] || { echo "ERROR: DB_HOST is missing from the ENV_FILE secret."; exit 1; }
case "$(value DB_HOST)" in localhost|127.0.0.1|db) echo "ERROR: DB_HOST points at the container itself. Use the RDS address."; exit 1;; esac
PORT=$(value API_PORT)
PORT=${PORT:-8080}

# The API and the worker may each use up to 40% of the memory, so neither can
# take down nginx, SSH, or the other.
TOTAL=$(docker info --format '{{.MemTotal}}')
MEM=$(( TOTAL * 40 / 100 ))
WITH_BROWSER=()
run() {
  docker run --env-file "$ENVS" "${WITH_BROWSER[@]}" \
    -e APP_ENV=production -e APP_DEBUG=false -e SERVER_HOST=0.0.0.0 -e SERVER_PORT=8080 \
    -e TRUSTED_PROXIES='*' -e GOMEMLIMIT=$(( MEM * 9 / 10 )) \
    --cap-drop ALL --security-opt no-new-privileges:true --read-only --tmpfs /tmp \
    --memory "$MEM" --memory-swap "$MEM" --pids-limit 512 --ulimit nofile=65536:65536 \
    --log-opt max-size=20m --log-opt max-file=5 \
    -v "$NAME-uploads:/srv/njia/storage" "$@"
}

docker pull -q "$IMAGE"

# The browser that fills in employers' web forms. It holds no secrets, and only
# the worker shares its network. Without it those forms are left to the users,
# so nothing here stops the deploy.
BROWSER="$NAME-browser" BROWSER_IMAGE=chromedp/headless-shell:stable BROWSER_UP=0
start_browser() {
  if [ "$TOTAL" -lt 1800000000 ]; then
    echo "NOTE: web forms aren't filled in: this server has $(( TOTAL / 1048576 )) MB of memory and the browser needs about 1800."
    return 1
  fi
  if ! docker image inspect "$BROWSER_IMAGE" >/dev/null 2>&1 && [ "$(df -Pm "$(docker info --format '{{.DockerRootDir}}')" 2>/dev/null | awk 'NR==2{print $4}')" -lt 2500 ] 2>/dev/null; then
    echo "NOTE: web forms aren't filled in: there isn't enough disk space for the browser."
    return 1
  fi
  docker pull -q "$BROWSER_IMAGE" >/dev/null 2>&1 || docker image inspect "$BROWSER_IMAGE" >/dev/null 2>&1 || return 1
  docker network inspect "$BROWSER" >/dev/null 2>&1 || docker network create "$BROWSER" >/dev/null || return 1
  # The old worker may be in the middle of a form, so it stops first.
  docker stop -t 300 "$NAME-worker" >/dev/null 2>&1 || true
  docker rm -f "$BROWSER" >/dev/null 2>&1 || true
  docker run -d --name "$BROWSER" --restart unless-stopped --network "$BROWSER" --network-alias browser \
    --cap-drop ALL --security-opt no-new-privileges:true --user 65534:65534 -e HOME=/tmp \
    --read-only --tmpfs /tmp:size=256m --shm-size 256m \
    --memory 900m --memory-swap 900m --oom-score-adj 600 --cpus 1 --pids-limit 512 \
    --log-opt max-size=5m --log-opt max-file=2 "$BROWSER_IMAGE" >/dev/null || return 1
  for _ in $(seq 1 15); do
    if docker logs "$BROWSER" 2>&1 | grep -q 'DevTools listening'; then return 0; fi
    sleep 1
  done
  docker logs --tail 20 "$BROWSER" 2>&1 || true
  return 1
}
echo "Migrating the database..."
run --rm "$IMAGE" migrate --force

if start_browser; then
  BROWSER_UP=1
  WITH_BROWSER=(-e BROWSER_URL=ws://browser:9222)
  echo "The browser for web forms is up."
else
  docker rm -f "$BROWSER" >/dev/null 2>&1 || true
  echo "Going on without the browser for web forms."
fi

# The API listens on this machine only: nginx or Caddy handles HTTPS.
docker rm -f "$NAME-old" >/dev/null 2>&1 || true
if docker container inspect "$NAME" >/dev/null 2>&1; then
  docker stop -t 30 "$NAME" >/dev/null
  docker rename "$NAME" "$NAME-old"
fi
UP=0
if run -d --name "$NAME" --restart unless-stopped -p "127.0.0.1:$PORT:8080" "$IMAGE" serve >/dev/null; then
  for _ in $(seq 1 20); do
    if docker exec "$NAME" wget -qO /dev/null http://127.0.0.1:8080/up 2>/dev/null; then UP=1; break; fi
    sleep 2
  done
fi
if [ "$UP" != 1 ]; then
  echo "ERROR: the new API did not come up. Its last lines:"
  docker logs --tail 50 "$NAME" 2>&1 || true
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  if docker container inspect "$NAME-old" >/dev/null 2>&1; then
    docker rename "$NAME-old" "$NAME"
    docker start "$NAME" >/dev/null
    echo "The previous version is running again."
  fi
  docker start "$NAME-worker" >/dev/null 2>&1 || true
  exit 1
fi
docker rm "$NAME-old" >/dev/null 2>&1 || true
echo "API is up on 127.0.0.1:$PORT."

# The worker sends applications and crawls the job boards. Let it finish what
# it's doing, so no application is sent twice.
docker stop -t 300 "$NAME-worker" >/dev/null 2>&1 || true
docker rm -f "$NAME-worker" >/dev/null 2>&1 || true
NETWORK=()
[ "$BROWSER_UP" != 1 ] || NETWORK=(--network "$BROWSER")
run -d "${NETWORK[@]}" --name "$NAME-worker" --restart unless-stopped "$IMAGE" queue:work --concurrency=4 >/dev/null
sleep 5
if [ "$(docker container inspect -f '{{.State.Running}} {{.RestartCount}}' "$NAME-worker")" != "true 0" ]; then
  echo "ERROR: the worker did not stay up. Its last lines:"
  docker logs --tail 50 "$NAME-worker" 2>&1
  exit 1
fi
echo "Worker is up."

# Remove this app's older images, and nothing else on the server.
docker images "${IMAGE%:*}" --format '{{.Repository}}:{{.Tag}}' | grep -vxF "$IMAGE" | xargs -r docker rmi >/dev/null 2>&1 || true
