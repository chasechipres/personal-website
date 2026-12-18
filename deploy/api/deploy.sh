#!/usr/bin/env bash
# Build the API image for the VM (linux/arm64), upload it and switch to it.
#
#   deploy/api/deploy.sh             # build HEAD, ship it, check https://chasechipres.com/api/health
#   deploy/api/deploy.sh --rollback  # switch back to the previous image
#
# Builds off the VM (laptop or CI): the Dockerfile cross-compiles, so no ARM emulation is needed.
# Uploads as the restricted "deploy" user, which may only write the website folder and run the
# root-owned update script (deploy/api/update.sh) through sudo. Needs docker with buildx, ssh, curl.
set -euo pipefail

HOST="${DEPLOY_HOST:-chasechipres-deploy}"
INBOX=/var/www/chasechipres/api-images
cd "$(dirname "$0")/../.."

if [[ "${1:-}" == "--rollback" ]]; then
  ssh "$HOST" sudo /usr/local/sbin/chasechipres-api-update --rollback
  exit 0
fi

[[ -z "$(git status --porcelain -- api)" ]] || { echo "api/ has uncommitted changes; commit them first." >&2; exit 1; }
sha=$(git rev-parse --short=12 HEAD)
image="chasechipres-api:$sha"

echo "Building $image for linux/arm64..."
docker buildx build --platform linux/arm64 --build-arg VERSION="$sha" -t "$image" \
  --output "type=docker,dest=-" api/ |
  gzip -1 |
  ssh "$HOST" "set -e; cat > $INBOX/api-image.tar.gz.part && mv -f $INBOX/api-image.tar.gz.part $INBOX/api-image.tar.gz"

echo "Switching the API to $sha..."
ssh "$HOST" sudo /usr/local/sbin/chasechipres-api-update

echo "Checking https://chasechipres.com/api/health ..."
for _ in 1 2 3 4 5; do
  if curl -fsS https://chasechipres.com/api/health | grep -q "\"version\":\"$sha\""; then
    echo "Live: $sha"
    exit 0
  fi
  sleep 3
done
echo "Deployed, but the live API didn't report $sha. Check it, or run: deploy/api/deploy.sh --rollback" >&2
exit 1
