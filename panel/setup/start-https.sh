#!/bin/sh
set -eu
base=/usr/local/lib/ufi003-panel
# Type=simple keeps this wait independent of SSH, the AP and system startup.
if [ ! -e /run/systemd/timesync/synchronized ]; then
    echo 'Waiting for systemd-timesyncd before starting HTTPS'
    until [ -e /run/systemd/timesync/synchronized ]; do sleep 10; done
fi
exec "$base/caddy" run --config "$base/Caddyfile" --adapter caddyfile
