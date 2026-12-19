#!/bin/sh
# Writes .env.production with new secrets. Run it once on the server.
set -eu
cd "$(dirname "$0")/.."
if [ -e .env.production ]; then
  echo ".env.production already exists; nothing changed."
  exit 0
fi
umask 077
sed -e "s|^APP_KEY=.*|APP_KEY=base64:$(openssl rand -base64 32)|" \
  -e "s|^DB_PASSWORD=.*|DB_PASSWORD=$(openssl rand -hex 24)|" \
  -e "s|^ADMIN_PASSWORD=.*|ADMIN_PASSWORD=$(openssl rand -hex 12)|" \
  docker/env.example > .env.production
echo "Wrote .env.production. Fill in the addresses and Google keys at the top, then deploy."
