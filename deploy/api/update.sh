#!/usr/bin/env bash
# Switch the API to a newly uploaded image, or back to the previous one. Runs as root on the VM.
#
# Installed as /usr/local/sbin/chasechipres-api-update. The restricted "deploy" user may run it
# through sudo (and nothing else), so CI can ship the API without holding Docker access itself:
#
#   sudo chasechipres-api-update              # load INBOX/api-image.tar.gz and switch to it
#   sudo chasechipres-api-update --rollback   # switch back to the previous image
#
# The new image is tagged chasechipres-api:current and the old one chasechipres-api:previous. If
# the new container isn't healthy within 60s, the previous image is put back automatically.
set -euo pipefail

COMPOSE_DIR=/opt/chasechipres
INBOX=/var/www/chasechipres/api-images
TARBALL="$INBOX/api-image.tar.gz"
REPO=chasechipres-api

compose() { docker compose --project-directory "$COMPOSE_DIR" -f "$COMPOSE_DIR/docker-compose.yml" "$@"; }

switch_to_current() {
  compose up -d --no-deps --wait --wait-timeout 60 api
}

if [[ "${1:-}" == "--rollback" ]]; then
  docker image inspect "$REPO:previous" >/dev/null 2>&1 || { echo "No previous image to roll back to" >&2; exit 1; }
  docker tag "$REPO:current" "$REPO:rollback-tmp"
  docker tag "$REPO:previous" "$REPO:current"
  docker tag "$REPO:rollback-tmp" "$REPO:previous"
  docker rmi "$REPO:rollback-tmp" >/dev/null
  switch_to_current
  echo "Rolled back. Live: $(docker image inspect "$REPO:current" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}')"
  exit 0
fi
[[ $# -eq 0 ]] || { echo "Usage: $0 [--rollback]" >&2; exit 2; }

[[ -f "$TARBALL" ]] || { echo "No image at $TARBALL" >&2; exit 1; }

# Only accept an image named chasechipres-api:<git sha>.
loaded=$(gunzip -c "$TARBALL" | docker load | sed -n 's/^Loaded image: //p' | tail -n 1)
[[ "$loaded" =~ ^$REPO:[0-9a-f]{7,40}$ ]] || { echo "Unexpected image in tarball: '$loaded'" >&2; exit 1; }
rm -f "$TARBALL"

# Remember the old previous image so a failed switch leaves both tags as they were.
docker image inspect "$REPO:previous" >/dev/null 2>&1 && docker tag "$REPO:previous" "$REPO:previous-old"
had_current=false
if docker image inspect "$REPO:current" >/dev/null 2>&1; then
  had_current=true
  docker tag "$REPO:current" "$REPO:previous"
fi
docker tag "$loaded" "$REPO:current"

if ! switch_to_current; then
  echo "New image didn't become healthy. Last API logs:" >&2
  compose logs --tail 30 api >&2 || true
  if $had_current; then
    docker tag "$REPO:previous" "$REPO:current"
    if docker image inspect "$REPO:previous-old" >/dev/null 2>&1; then
      docker tag "$REPO:previous-old" "$REPO:previous"
    fi
    switch_to_current || true
    echo "Restored the previous image." >&2
  fi
  docker rmi "$loaded" "$REPO:previous-old" >/dev/null 2>&1 || true
  exit 1
fi

# Drop every other tag of the API image. current and previous keep their own tags, so removing
# a tag only deletes an image that neither of them uses.
docker image ls "$REPO" --format '{{.Repository}}:{{.Tag}}' | while read -r ref; do
  [[ "$ref" == "$REPO:current" || "$ref" == "$REPO:previous" ]] || docker rmi "$ref" >/dev/null 2>&1 || true
done

echo "Live: $loaded"
