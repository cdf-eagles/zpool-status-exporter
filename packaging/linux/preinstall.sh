#!/bin/sh
set -e

# The sysusers.d file declares the same account; this creates it where the
# package manager does not read that file.
if ! getent group zpool_status_exporter > /dev/null 2>&1; then
    groupadd -r zpool_status_exporter
fi
if ! getent passwd zpool_status_exporter > /dev/null 2>&1; then
    useradd -r -g zpool_status_exporter -d / -s /usr/sbin/nologin \
        -c "zpool-status-exporter" zpool_status_exporter
fi
