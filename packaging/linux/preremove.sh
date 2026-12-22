#!/bin/sh
set -e

# RPM passes the number of remaining package instances: 0 on erase, 1 or more
# on upgrade. Debian passes "remove" or "upgrade".
case "${1:-}" in
    0 | remove)
        if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
            for unit in zpool-status-exporter.service zpool-status-exporter-unprivileged.service; do
                systemctl stop "${unit}" || true
                systemctl disable "${unit}" || true
            done
        fi
        ;;
esac
