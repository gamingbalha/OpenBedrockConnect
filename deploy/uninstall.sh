#!/usr/bin/env bash
# Removes the Open Bedrock Connect service. Asks before deleting your saved servers.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this as root" >&2
  exit 1
fi

systemctl disable --now obc 2>/dev/null || true
rm -f /etc/systemd/system/obc.service /usr/local/bin/obc
rm -rf /etc/systemd/system/obc.service.d
systemctl daemon-reload
echo "The service is removed."

read -r -p "Also delete your saved servers and password in /var/lib/obc? [y/N] " answer
case "$answer" in
  y | Y | yes | YES)
    rm -rf /var/lib/obc
    if id obc >/dev/null 2>&1; then
      userdel obc
    fi
    echo "Saved servers, password and the obc user are deleted."
    ;;
  *)
    echo "Kept /var/lib/obc. Re-installing later brings everything back."
    ;;
esac
