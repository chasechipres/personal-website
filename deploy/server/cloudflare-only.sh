#!/usr/bin/env bash
# Only accept web traffic (ports 80 and 443) from Cloudflare, so nobody who learns the
# server's IP can skip Cloudflare's cache, DDoS protection and firewall. SSH (port 22) and
# every other port are left alone.
#
# Installed on the server at /usr/local/sbin/cloudflare-only and run as root by
# cloudflare-only.service at boot and by cloudflare-only.timer once a day, so the allow list
# follows Cloudflare's published ranges (https://www.cloudflare.com/ips/).
#
#   cloudflare-only           fetch Cloudflare's ranges and apply them
#   cloudflare-only --status  show the active rules
#   cloudflare-only --off     remove the rules (ports 80 and 443 open to everyone again)
#
# Safe to rerun. If the download fails or looks wrong, the last good list is used; if there is
# none, nothing is changed. Rules are swapped in one step: the new chain is fully built before
# INPUT points at it, so there's no moment where Cloudflare is blocked.
set -euo pipefail

PORTS=80,443
CHAINS=(CF-WEB-A CF-WEB-B)
STATE_DIR=/var/lib/cloudflare-only
URL=https://www.cloudflare.com/ips
# Cloudflare publishes about 15 IPv4 and 7 IPv6 ranges; far fewer means a bad download.
MIN_V4=10
MIN_V6=4

ipv4_re='^([0-9]{1,3}\.){3}[0-9]{1,3}/([0-9]|[12][0-9]|3[0-2])$'
ipv6_re='^[0-9a-fA-F:]+:[0-9a-fA-F:]*/([0-9]|[1-9][0-9]|1[01][0-9]|12[0-8])$'

log() { echo "cloudflare-only: $*" >&2; }

# Print the ranges for v4 or v6: a fresh download if it looks right, otherwise the last good list.
ranges() {
  local family=$1 re min cache fresh
  if [[ $family == v4 ]]; then re=$ipv4_re min=$MIN_V4; else re=$ipv6_re min=$MIN_V6; fi
  cache="$STATE_DIR/ips-$family"
  if fresh=$(curl -fsSL --max-time 20 --retry 3 "$URL-$family" | tr -d '\r' | sed '/^$/d') \
    && [[ $(wc -l <<<"$fresh") -ge $min ]] \
    && ! grep -Evq "$re" <<<"$fresh"; then
    install -d -m 755 "$STATE_DIR"
    printf '%s\n' "$fresh" >"$cache.tmp" && mv -f "$cache.tmp" "$cache"
    printf '%s\n' "$fresh"
  elif [[ -s $cache ]]; then
    log "couldn't get a valid $family list from $URL-$family; using the last good one"
    cat "$cache"
  else
    log "couldn't get a valid $family list and have no saved one; leaving $family rules as they are"
    return 1
  fi
}

# The chain INPUT currently sends web traffic to, if any.
active_chain() {
  local cmd=$1 c
  for c in "${CHAINS[@]}"; do
    if $cmd -w -C INPUT -p tcp -m multiport --dports "$PORTS" -j "$c" 2>/dev/null; then
      echo "$c"
      return
    fi
  done
}

drop_chain() {
  local cmd=$1 c=$2
  while $cmd -w -D INPUT -p tcp -m multiport --dports "$PORTS" -j "$c" 2>/dev/null; do :; done
  if $cmd -w -n -L "$c" >/dev/null 2>&1; then
    $cmd -w -F "$c"
    $cmd -w -X "$c"
  fi
}

apply() {
  local cmd=$1 list=$2 old new cidr
  old=$(active_chain "$cmd")
  if [[ $old == "${CHAINS[0]}" ]]; then new=${CHAINS[1]}; else new=${CHAINS[0]}; fi
  # Build the new chain completely before anything points at it.
  drop_chain "$cmd" "$new"
  $cmd -w -N "$new"
  while read -r cidr; do
    $cmd -w -A "$new" -s "$cidr" -j ACCEPT
  done <<<"$list"
  $cmd -w -A "$new" -j DROP
  # Switch over, then retire the old chain.
  $cmd -w -I INPUT 1 -p tcp -m multiport --dports "$PORTS" -j "$new"
  [[ -n $old ]] && drop_chain "$cmd" "$old"
  log "$cmd: ports $PORTS now only accept $(wc -l <<<"$list") Cloudflare ranges ($new)"
}

families() {
  echo "iptables v4"
  # Skip IPv6 when the kernel has it switched off.
  if command -v ip6tables >/dev/null && [[ -e /proc/net/if_inet6 ]]; then echo "ip6tables v6"; fi
}

[[ $EUID -eq 0 ]] || { log "run as root"; exit 1; }

case "${1:-}" in
  --status)
    while read -r cmd _; do
      c=$(active_chain "$cmd")
      if [[ -n $c ]]; then
        echo "== $cmd: ports $PORTS go through $c"
        $cmd -w -n -L "$c"
      else
        echo "== $cmd: not active (ports $PORTS are open to everyone)"
      fi
    done < <(families)
    ;;
  --off)
    while read -r cmd _; do
      for c in "${CHAINS[@]}"; do drop_chain "$cmd" "$c"; done
      log "$cmd: removed; ports $PORTS are open to everyone again"
    done < <(families)
    ;;
  "")
    status=0
    while read -r cmd family; do
      if list=$(ranges "$family"); then apply "$cmd" "$list"; else status=1; fi
    done < <(families)
    exit "$status"
    ;;
  *)
    echo "usage: cloudflare-only [--status | --off]" >&2
    exit 2
    ;;
esac
