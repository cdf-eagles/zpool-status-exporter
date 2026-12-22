#!/bin/sh
#
# Install the FreeBSD package, check its files and its account, start the
# exporter through its rc script as the unprivileged account and as root,
# restart it across a change of that account and after an upgrade, and remove
# the package. Run as root on FreeBSD with the ZFS module loaded;
# it changes /etc/rc.conf and removes its changes on exit.
#
# Usage: check-freebsd-pkg.sh <package>

set -eu

if [ "$#" -ne 1 ]; then
    echo "usage: $0 <package>" >&2
    exit 64
fi

package=$1
account=zpool_status_exporter
preferred_id=710
address=127.0.0.1:10058
exporter=/usr/local/bin/zpool-status-exporter

fail() {
    echo "check-freebsd-pkg: $*" >&2
    exit 1
}

cleanup() {
    status=$?
    trap - EXIT
    service zpool_status_exporter onestop > /dev/null 2>&1 || true
    sysrc -x zpool_status_exporter_smart zpool_status_exporter_listen_address > /dev/null 2>&1 || true
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

[ "$(id -u)" -eq 0 ] || fail "must run as root"
[ -f "$package" ] || fail "no package at ${package}"

id_was_free=yes
if pw usershow -u "$preferred_id" > /dev/null 2>&1 || pw groupshow -g "$preferred_id" > /dev/null 2>&1; then
    id_was_free=no
fi

pkg add "$package"
for f in "$exporter" \
    /usr/local/etc/rc.d/zpool_status_exporter \
    /usr/local/share/man/man8/zpool-status-exporter.8.gz; do
    [ -f "$f" ] || fail "not installed: ${f}"
done
pw usershow "$account" > /dev/null 2>&1 || fail "the package did not create the user ${account}"
pw groupshow "$account" > /dev/null 2>&1 || fail "the package did not create the group ${account}"
echo "account: $(id "$account")"
if [ "$id_was_free" = yes ] && [ "$(id -u "$account")" -ne "$preferred_id" ]; then
    fail "${account} did not get the free user number ${preferred_id}"
fi

# configure <smart: YES or NO>
configure() {
    sysrc zpool_status_exporter_smart="$1" zpool_status_exporter_listen_address="$address" > /dev/null
}

# expect_user <user> <case>: the exporter answers, and only that user runs it.
expect_user() {
    tries=0
    until fetch -q -T 5 -o - "http://${address}/metrics" 2> /dev/null |
        grep -q '^zfs_exporter_collector_up{collector="arc"} 1$'; do
        tries=$((tries + 1))
        [ "$tries" -lt 30 ] || fail "no metrics: $2"
        sleep 1
    done
    pgrep -u "$1" -f "$exporter" > /dev/null || fail "the exporter does not run as $1: $2"
    for other in root "$account"; do
        if [ "$other" != "$1" ] && pgrep -u "$other" -f "$exporter" > /dev/null; then
            fail "an exporter still runs as ${other}: $2"
        fi
    done
    service zpool_status_exporter onestatus
    echo "ok: runs as $1: $2"
}

stop_and_check() {
    service zpool_status_exporter onestop
    tries=0
    while pgrep -f "$exporter" > /dev/null; do
        tries=$((tries + 1))
        [ "$tries" -lt 15 ] || fail "the exporter is still running after onestop"
        sleep 1
    done
}

configure NO
service zpool_status_exporter onestart
expect_user "$account" "start with SMART off"
stop_and_check

configure YES
service zpool_status_exporter onestart
expect_user root "start with SMART on"
configure NO
service zpool_status_exporter onerestart
expect_user "$account" "restart after SMART is turned off"
configure YES
service zpool_status_exporter onerestart
expect_user root "restart after SMART is turned on"
stop_and_check

# Releases before 1.3.0 ran the exporter as root with these pidfiles.
daemon -f -r -S -T zpool_status_exporter -P /var/run/zpool_status_exporter_supervisor.pid \
    -p /var/run/zpool_status_exporter.pid "$exporter" --web.listen-address="$address"
expect_user root "started by an earlier release"
configure NO
service zpool_status_exporter onerestart
expect_user "$account" "restart after an upgrade with SMART off"
stop_and_check

pkg delete -y zpool-status-exporter
[ ! -e "$exporter" ] || fail "${exporter} is still installed after pkg delete"
pw usershow "$account" > /dev/null 2>&1 || fail "pkg delete removed the user ${account}"
echo "check-freebsd-pkg: install, account, both run modes, restarts between them, an upgrade, and removal passed"
