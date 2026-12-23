#!/usr/bin/env bash
# Installs or updates Open Bedrock Connect as a system service.
# Usage (as root): bash install.sh [path/to/obc-linux-<arch>]
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
data=/var/lib/obc
unit=/etc/systemd/system/obc.service
dropin=/etc/systemd/system/obc.service.d

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this as root" >&2
  exit 1
fi

# Pick the program for this machine unless one was given.
if [ $# -ge 1 ]; then
  bin="$1"
else
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) echo "Unsupported machine type: $(uname -m)" >&2; exit 1 ;;
  esac
  bin="$here/obc-linux-$arch"
fi
if [ ! -f "$bin" ]; then
  echo "Program not found: $bin" >&2
  exit 1
fi
if [ ! -f "$here/obc.service" ]; then
  echo "obc.service must be in the same folder as this script" >&2
  exit 1
fi

# 1. A system user without login or home of its own.
if ! id obc >/dev/null 2>&1; then
  useradd --system --home-dir "$data" --no-create-home --shell /usr/sbin/nologin obc
fi

# 2. The data folder (existing contents are kept).
install -d -m 0700 -o obc -g obc "$data"

# 3. The program.
if systemctl is-active --quiet obc; then
  systemctl stop obc
fi
install -m 0755 "$bin" /usr/local/bin/obc

# 4. The web password.
if [ ! -f "$data/password" ]; then
  out="$(/usr/local/bin/obc reset-password -data "$data")"
  echo
  echo "=================================================="
  echo "  WRITE THIS DOWN - you need it to open the page"
  echo "  $out"
  echo "=================================================="
  echo
else
  echo "Keeping your existing web password."
fi

# 5. The service. A re-run starts from the full sandbox again (other drop-ins are kept).
rm -f "$dropin/lxc.conf"
install -m 0644 "$here/obc.service" "$unit"
systemctl daemon-reload
systemctl enable obc
systemctl restart obc || true # a failed start is handled below, not by set -e

# 6. Unprivileged LXC containers without "nesting" can't set up the sandbox (status 226).
sleep 3
if ! systemctl is-active --quiet obc &&
  [ "$(systemctl show -p ExecMainStatus --value obc)" = "226" ]; then
  mkdir -p "$dropin"
  cat >"$dropin/lxc.conf" <<'EOF'
[Service]
PrivateTmp=no
PrivateDevices=no
ProtectSystem=no
ProtectHome=no
ProtectKernelTunables=no
ProtectKernelModules=no
ProtectKernelLogs=no
ProtectControlGroups=no
ProtectClock=no
ProtectHostname=no
ReadWritePaths=
EOF
  systemctl daemon-reload
  systemctl restart obc || true
  echo "WARNING: This container doesn't allow systemd's filesystem sandboxing; it was relaxed. Enable 'nesting' on the LXC in Proxmox and re-run this installer to restore it."
  sleep 3
fi

# 7. Give up loudly if it still doesn't run.
if ! systemctl is-active --quiet obc; then
  echo "Open Bedrock Connect did not start. Last log lines:" >&2
  journalctl -u obc -n 30 --no-pager >&2 || true
  exit 1
fi

# 8. Where to find it.
echo
echo "Open Bedrock Connect is running. Open one of these in a browser on your home network:"
ips="$(ip -4 -o addr show scope global 2>/dev/null | awk '{print $4}' | cut -d/ -f1)"
if [ -z "$ips" ]; then
  ips="$(hostname -I | tr ' ' '\n' | grep -E '^[0-9]+\.' || true)"
fi
for ip in $ips; do
  echo "  https://$ip:8443"
done
echo "Your browser will warn about the certificate. That is expected: the page made its own. Accept it once."
