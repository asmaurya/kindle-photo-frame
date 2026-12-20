#!/usr/bin/env bash
# Deploy raspi web service to a Raspberry Pi over SSH (full repo needed for Docker build).
set -euo pipefail

RASPI_DIR="$(cd "$(dirname "$0")/.." && pwd)"
REPO_ROOT="$(cd "${RASPI_DIR}/.." && pwd)"
HOST="${RASPI_HOST:?Set RASPI_HOST (e.g. raspberrypi.local)}"
USER="${RASPI_USER:-pi}"
SSH_KEY="${RASPI_SSH_KEY:-}"
REMOTE_DIR="${RASPI_REMOTE_DIR:-/opt/kindle-photo-frame}"

SSH_OPTS=(-o StrictHostKeyChecking=accept-new)
if [[ -n "$SSH_KEY" ]]; then
  SSH_OPTS+=(-i "$SSH_KEY")
fi

TARGET="${USER}@${HOST}"

echo "Checking SSH to ${TARGET}..."
ssh "${SSH_OPTS[@]}" "$TARGET" "uname -a"

echo "Syncing repository to ${REMOTE_DIR}..."
ssh "${SSH_OPTS[@]}" "$TARGET" "sudo mkdir -p ${REMOTE_DIR} && sudo chown ${USER} ${REMOTE_DIR}"
RSYNC_SSH=(ssh "${SSH_OPTS[@]}")
rsync -avz --delete -e "${RSYNC_SSH[*]}" \
  --exclude '.git' --exclude '.venv' --exclude 'raspi/.venv' \
  "$REPO_ROOT/" "$TARGET:${REMOTE_DIR}/"

echo "Building and starting Docker Compose..."
ssh "${SSH_OPTS[@]}" "$TARGET" bash -s <<EOF
set -euo pipefail
cd ${REMOTE_DIR}/raspi
if ! command -v docker >/dev/null; then
  echo "Docker not found on Pi. Install Docker first: https://docs.docker.com/engine/install/debian/"
  exit 1
fi
export KINDLE_PREP_TOKEN="${KINDLE_PREP_TOKEN:-}"
docker compose build --pull
docker compose up -d
docker compose ps
EOF

echo "Done. Open http://${HOST}:8765/ on your LAN."