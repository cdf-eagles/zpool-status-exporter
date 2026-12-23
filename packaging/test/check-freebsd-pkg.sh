#!/bin/sh
#
# Install the FreeBSD package, check its files and its account, start the
# exporter through its rc script as the unprivileged account and as root,
# restart it across a change of that account and after an upgrade, start it with
# a web configuration file, and remove the package. Run as root on FreeBSD with the ZFS module loaded;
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
web_dir=/usr/local/etc/zpool-status-exporter-test

fail() {
    echo "check-freebsd-pkg: $*" >&2
    exit 1
}

cleanup() {
    status=$?
    trap - EXIT
    service zpool_status_exporter onestop > /dev/null 2>&1 || true
    for variable in smart listen_address web_config datasets_exclude args; do
        sysrc -x "zpool_status_exporter_${variable}" > /dev/null 2>&1 || true
    done
    rm -rf "$web_dir"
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
    configure_smart=$1
    sysrc zpool_status_exporter_smart="$configure_smart" zpool_status_exporter_listen_address="$address" > /dev/null
}

# expect_user <user> <case>: the exporter answers, and only that user runs it.
expect_user() {
    expect_name=$1
    expect_case=$2
    tries=0
    until fetch -q -T 5 -o - "http://${address}/metrics" 2> /dev/null |
        grep -q '^zfs_exporter_collector_up{collector="arc"} 1$'; do
        tries=$((tries + 1))
        [ "$tries" -lt 30 ] || fail "no metrics: ${expect_case}"
        sleep 1
    done
    pgrep -u "$expect_name" -f "$exporter" > /dev/null || fail "the exporter does not run as ${expect_name}: ${expect_case}"
    for other in root "$account"; do
        if [ "$other" != "$expect_name" ] && pgrep -u "$other" -f "$exporter" > /dev/null; then
            fail "an exporter still runs as ${other}: ${expect_case}"
        fi
    done
    service zpool_status_exporter onestatus
    echo "ok: runs as ${expect_name}: ${expect_case}"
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

# The dataset expression and the empty list, in both run modes: rc.subr(8)
# starts an unprivileged service through two more shells.
expression='no-such-pool/(a|b)[$].*\.x(/.*)?'
sysrc zpool_status_exporter_datasets_exclude="$(printf '%s' "$expression" | sed 's/[\\$]/\\&/g')" \
    zpool_status_exporter_args="--collector.kstat.groups= --no-collector.smart.attribute-limits" > /dev/null
for smart in NO YES; do
    configure "$smart"
    service zpool_status_exporter onestart
    case "$smart" in YES) user=root ;; *) user=$account ;; esac
    expect_user "$user" "start with filters"
    # procstat can fail at random with "Cannot allocate memory".
    tries=0
    until procstat -e "$(cat /var/run/zpool_status_exporter/exporter.pid)" |
        grep -Fq "ZPOOL_STATUS_EXPORTER_DATASETS_EXCLUDE=${expression}"; do
        tries=$((tries + 1))
        [ "$tries" -lt 10 ] || fail "the dataset expression did not reach the exporter unchanged as ${user}"
        sleep 1
    done
    if fetch -q -T 5 -o - "http://${address}/metrics" | grep -q '^zfs_abd_'; then
        fail "a kernel statistic group is exported with an empty group list"
    fi
    echo "ok: the filters reach the exporter as ${user}"
    stop_and_check
done
sysrc -x zpool_status_exporter_datasets_exclude zpool_status_exporter_args > /dev/null
configure NO

install -d -o root -g "$account" -m 0750 "$web_dir"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
    -subj /CN=localhost -keyout "${web_dir}/key.pem" -out "${web_dir}/cert.pem" 2> /dev/null
cat > "${web_dir}/web-config.yml" << EOF
tls_server_config:
  cert_file: ${web_dir}/cert.pem
  key_file: ${web_dir}/key.pem
EOF
chown "root:${account}" "$web_dir"/*
chmod 0640 "$web_dir"/*
sysrc zpool_status_exporter_web_config="${web_dir}/web-config.yml" > /dev/null
service zpool_status_exporter onestart
tries=0
until [ "$(fetch -q -T 5 --no-verify-peer --no-verify-hostname -o - "https://${address}/healthz" 2> /dev/null)" = ok ]; do
    tries=$((tries + 1))
    [ "$tries" -lt 30 ] || fail "no answer over TLS with a web configuration file"
    sleep 1
done
if fetch -q -T 5 -o /dev/null "http://${address}/metrics" 2> /dev/null; then
    fail "metrics are served over plain HTTP with a web configuration file"
fi
echo "ok: the web configuration file turns on TLS"
stop_and_check
rm -r "$web_dir"
if service zpool_status_exporter onestart; then
    fail "the service starts without its web configuration file"
fi
echo "ok: a missing web configuration file stops the start"

pkg delete -y zpool-status-exporter
[ ! -e "$exporter" ] || fail "${exporter} is still installed after pkg delete"
pw usershow "$account" > /dev/null 2>&1 || fail "pkg delete removed the user ${account}"
echo "check-freebsd-pkg: install, account, both run modes, restarts between them, an upgrade, filters, a web configuration file, and removal passed"
