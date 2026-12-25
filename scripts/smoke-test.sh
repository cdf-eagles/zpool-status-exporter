#!/bin/sh
#
# Run the exporter against a real ZFS pool, a mirror of two files, and check that
# every collector except smart succeeds and that the metrics describe the pool.
# Run as root on FreeBSD or Linux with OpenZFS 2.3 or later. The pool and its
# backing files are removed on exit.
#
# Usage: smoke-test.sh <exporter> [<output-directory>]
#
# With an output directory, the scraped metrics, the exporter's log, and the
# command output the collectors read are saved there. With SMOKE_TEST_USER
# set, the exporter runs as that user, who must be able to execute it. With
# SMOKE_TEST_UNIT set to an installed systemd unit, without ".service", that
# unit runs the exporter; the unit zpool-status-exporter also runs the smart
# collector.
#
# SMOKE_TEST_DISKS="<disk> <disk>" makes the pool from two empty disks, which
# are erased, in place of two files. The smart collector, if it runs, must then
# read both.

set -eu

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
    echo "usage: $0 <exporter> [<output-directory>]" >&2
    exit 64
fi

exporter=$1
outdir=${2:-}
port=${SMOKE_TEST_PORT:-19058}
run_as=${SMOKE_TEST_USER:-}
unit=${SMOKE_TEST_UNIT:-}
disks=${SMOKE_TEST_DISKS:-}
listen="--web.listen-address=127.0.0.1:${port}"
pool="zsesmoke$$"
url="http://127.0.0.1:${port}"
collectors="pool iostat iostat_histograms arc kstat datasets"
exporter_pid=
home=
failed=0

fail() {
    echo "smoke-test: $*" >&2
    exit 1
}

[ "$(id -u)" -eq 0 ] || fail "must run as root"
[ -f "$exporter" ] || fail "no exporter at ${exporter}"
[ -x "$exporter" ] || fail "${exporter} is not executable"
if [ -n "$run_as" ]; then
    id "$run_as" > /dev/null 2>&1 || fail "no user ${run_as}"
fi
if [ -n "$unit" ]; then
    systemctl cat "$unit" > /dev/null 2>&1 || fail "no unit ${unit}"
    ! systemctl is-active -q "$unit" || fail "the unit ${unit} is already running"
    drop_in="/run/systemd/system/${unit}.service.d"
fi
if [ -n "$disks" ]; then
    # shellcheck disable=SC2086
    set -- $disks
    [ "$#" -eq 2 ] || fail "SMOKE_TEST_DISKS must name two disks"
    for disk in "$@"; do
        [ -b "$disk" ] || [ -c "$disk" ] || fail "${disk} is not a disk"
    done
fi
zpool status -j > /dev/null 2>&1 || fail "zpool status -j failed; OpenZFS 2.3 or later is needed"

work=$(mktemp -d "${TMPDIR:-/tmp}/zse-smoke.XXXXXX")
if [ -n "$outdir" ]; then
    mkdir -p "$outdir"
fi
metrics="${work}/metrics.txt"

cleanup() {
    status=$?
    trap - EXIT
    if [ -n "$unit" ]; then
        systemctl stop "$unit" || true
        journalctl -u "$unit" -o cat --no-pager > "${work}/exporter.log" 2>&1 || true
        rm -rf "$drop_in"
        systemctl daemon-reload || true
    elif [ -n "$exporter_pid" ]; then
        kill "$exporter_pid" 2> /dev/null || true
        wait "$exporter_pid" 2> /dev/null || true
        pkill -f -- "$listen" 2> /dev/null || true
    fi
    if [ -n "$outdir" ]; then
        for f in metrics.txt exporter.log; do
            if [ -f "${work}/${f}" ]; then
                cp "${work}/${f}" "${outdir}/${f}"
            fi
        done
    fi
    if zpool list "$pool" > /dev/null 2>&1; then
        zpool destroy -f "$pool" || status=1
    fi
    if [ -n "$home" ] && [ -d "$home" ]; then
        rmdir "$home" || status=1
    fi
    rm -rf "$work"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

fetch_url() {
    fetch_from=$1
    if command -v curl > /dev/null 2>&1; then
        curl -fsS --max-time 10 "$fetch_from"
    else
        fetch -q -T 10 -o - "$fetch_from"
    fi
}

show_log() {
    if [ -n "$unit" ]; then
        journalctl -u "$unit" -o cat --no-pager
    else
        cat "${work}/exporter.log"
    fi
}

# capture <file> <command> [<argument>...]
capture() {
    capture_file="${outdir}/$1"
    shift
    if "$@" > "$capture_file" 2> "${capture_file}.stderr"; then
        echo "captured $*"
    else
        echo "not captured (exit $?): $*"
    fi
}

# The kstat files report a size of zero, so each is read, not copied.
capture_kstat() {
    find /proc/spl/kstat/zfs -type f | while read -r kstat_file; do
        kstat_copy="${outdir}/kstat/${kstat_file#/proc/spl/kstat/zfs/}"
        mkdir -p "$(dirname "$kstat_copy")"
        cat "$kstat_file" > "$kstat_copy" 2> /dev/null || true
    done
    echo "captured /proc/spl/kstat/zfs"
}

# check <metric-pattern> <any|positive|number> [<label-text>...]
# Passes when a sample of the metric holds every label text and its value is
# anything, above zero, or the number.
check() {
    check_metric=$1
    check_want=$2
    shift 2
    check_lines=$(grep -E "^${check_metric}(\\{| )" "$metrics" || true)
    for check_label in "$@"; do
        check_lines=$(printf '%s\n' "$check_lines" | grep -F -e "$check_label" || true)
    done
    if printf '%s\n' "$check_lines" | awk -v want="$check_want" '
        NF >= 2 {
            value = $NF + 0
            if (want == "any") found = 1
            else if (want == "positive") { if (value > 0) found = 1 }
            else if (value == want + 0) found = 1
        }
        END { exit found ? 0 : 1 }'; then
        echo "ok    ${check_metric} ${check_want} $*"
    else
        echo "FAIL  ${check_metric} ${check_want} $*"
        failed=1
    fi
}

# check_between <metric> <low> <high>
# Passes when the metric's value lies in the range.
check_between() {
    between_metric=$1
    between_low=$2
    between_high=$3
    if awk -v metric="$between_metric" -v low="$between_low" -v high="$between_high" '
        $1 == metric { found = ($2 + 0 >= low + 0 && $2 + 0 <= high + 0) }
        END { exit found ? 0 : 1 }' "$metrics"; then
        echo "ok    ${between_metric} between ${between_low} and ${between_high}"
    else
        echo "FAIL  ${between_metric} between ${between_low} and ${between_high}: $(grep "^${between_metric} " "$metrics" || echo "no sample")"
        failed=1
    fi
}

# check_disks
# Passes when the metrics tie each disk's vdev to the disk and, with the smart
# collector, to its SMART data.
check_disks() {
    for disk in $disks; do
        disk_name=$(readlink -f "$disk")
        disk_label="disk=\"${disk_name##*/}\""
        check zfs_disk_info 1 "$disk_label"
        check zfs_vdev_state 1 "$pool_label" "vdev=\"${disk##*/}\"" "$disk_label" "$leaf_label" 'state="ONLINE"'
        if [ "$unit" = zpool-status-exporter ]; then
            check zfs_smart_device_info 1 "$disk_label"
            check zfs_smart_device_up 1 "device=\"${disk_name##*/}\""
            check zfs_smart_healthy 1 "device=\"${disk_name##*/}\""
        fi
    done
}

# check_smart
# Passes when the exporter reads each disk that smartctl reads outside the
# unit. Bits 0 and 1 of smartctl's exit status mean that it read nothing.
check_smart() {
    smart_disks=0
    smartctl --scan-open > "${work}/scan.txt" || true
    while read -r smart_path _ smart_type _; do
        case "$smart_path" in
            /dev/*) ;;
            *) continue ;;
        esac
        smart_exit=0
        smartctl -j -x -n standby -d "$smart_type" "$smart_path" > /dev/null || smart_exit=$?
        if [ $((smart_exit & 3)) -eq 0 ]; then
            smart_disks=$((smart_disks + 1))
            check zfs_smart_device_up 1 "device=\"${smart_path##*/}\""
        fi
    done < "${work}/scan.txt"
    echo "SMART: ${smart_disks} disk(s) readable outside the unit"
}

zpool version
if [ -n "$disks" ]; then
    if command -v udevadm > /dev/null 2>&1; then
        udevadm settle
    fi
    # shellcheck disable=SC2086
    zpool create -m "${work}/mnt" "$pool" mirror $disks
else
    truncate -s 128M "${work}/disk0" "${work}/disk1"
    zpool create -m "${work}/mnt" "$pool" mirror "${work}/disk0" "${work}/disk1"
fi
zfs create "${pool}/data"
dd if=/dev/urandom of="${work}/mnt/data/file" bs=1048576 count=8 2> /dev/null
zfs snapshot "${pool}/data@smoke"
zfs create -o canmount=off "${pool}/off"
dd if=/dev/urandom of="${work}/key" bs=32 count=1 2> /dev/null
zfs create -o encryption=on -o keyformat=raw -o keylocation="file://${work}/key" "${pool}/locked"
zfs unmount "${pool}/locked"
zfs unload-key "${pool}/locked"
if [ -n "$unit" ]; then
    home="/home/${pool}"
    zfs create -o mountpoint="$home" "${pool}/home"
fi
zpool sync "$pool"
zpool scrub -w "$pool"
zpool trim -w "$pool"

# PATH holds nothing, so the exporter must find its programs by absolute path.
started=$(date +%s)
set -- "$listen" --collect.interval=1s --collect.dataset-interval=1s \
    --collector.iostat.histograms=vdev --collector.iostat.histogram-buckets=full
if [ -z "$unit" ]; then
    set -- "$@" --no-collector.smart
elif [ "$unit" = zpool-status-exporter ]; then
    collectors="${collectors} smart"
fi
if [ -n "$unit" ]; then
    mkdir -p "$drop_in"
    cat > "${drop_in}/smoke-test.conf" << EOT
[Service]
EnvironmentFile=
Environment="ZPOOL_STATUS_EXPORTER_ARGS=$*" PATH=/nonexistent
EOT
    systemctl daemon-reload
    systemctl start "$unit"
elif [ -z "$run_as" ]; then
    PATH=/nonexistent "$exporter" "$@" > "${work}/exporter.log" 2>&1 &
elif command -v runuser > /dev/null 2>&1; then
    runuser -u "$run_as" -- env PATH=/nonexistent "$exporter" "$@" > "${work}/exporter.log" 2>&1 &
else
    su -m "$run_as" -c "exec env PATH=/nonexistent \"${exporter}\" $*" \
        > "${work}/exporter.log" 2>&1 &
fi
if [ -n "$unit" ]; then
    exporter_pid=$(systemctl show -p MainPID --value "$unit")
    if [ "$exporter_pid" -eq 0 ]; then
        show_log >&2
        fail "the unit ${unit} did not start"
    fi
else
    exporter_pid=$!
fi

tries=0
while :; do
    waiting=
    if fetch_url "${url}/metrics" > "$metrics" 2> /dev/null; then
        for collector in $collectors; do
            if ! grep -q "^zfs_exporter_collector_up{collector=\"${collector}\"} 1\$" "$metrics"; then
                waiting="${waiting} ${collector}"
            fi
        done
    else
        waiting=" an answer from ${url}/metrics"
    fi
    [ -z "$waiting" ] && break
    tries=$((tries + 1))
    if [ "$tries" -ge 60 ] || ! kill -0 "$exporter_pid" 2> /dev/null; then
        echo "smoke-test: still waiting for:${waiting}" >&2
        show_log >&2
        exit 1
    fi
    sleep 1
done
answered=$(date +%s)

process=$exporter_pid
if [ -n "$run_as" ]; then
    process=$(pgrep -o -u "$run_as" -f -- "$listen") || fail "the exporter does not run as ${run_as}"
fi
resident_kib=$(ps -o rss= -p "$process" | tr -d ' ')
[ -n "$resident_kib" ] || fail "ps shows no resident size for process ${process}"

if [ -n "$outdir" ]; then
    capture zpool-version.txt zpool version
    capture zpool-status.json zpool status -j --json-int -p -t "$pool"
    capture zpool-list.json zpool list -j --json-int -v \
        -o name,size,allocated,free,checkpoint,expandsize,fragmentation,capacity,dedupratio,bcloneused,bclonesaved,bcloneratio "$pool"
    capture zpool-iostat.txt zpool iostat -Hpvl "$pool"
    capture zpool-iostat-histogram-vdevs.txt zpool iostat -wHpv "$pool"
    capture zfs-get.txt zfs get -r -Hp -o name,property,value -t filesystem,volume all "$pool"
    case "$(uname -s)" in
        FreeBSD)
            capture sysctl-kstat-zfs.txt sysctl -q kstat.zfs
            capture geom-disk-list.txt geom disk list
            capture glabel-status.txt glabel status
            ;;
        Linux)
            capture lsblk.json lsblk -J -p -o NAME,PKNAME,TYPE,MODEL,SERIAL,WWN
            capture_kstat
            if [ "$unit" = zpool-status-exporter ]; then
                capture smartctl-scan-open.txt smartctl --scan-open
            fi
            ;;
        *)
            echo "no platform capture for $(uname -s)"
            ;;
    esac
fi

pool_label="pool=\"${pool}\""
data_label="dataset=\"${pool}/data\""
leaf_label='vdev_type="file"'
if [ -n "$disks" ]; then
    leaf_label='vdev_type="disk"'
fi

[ "$(fetch_url "${url}/healthz")" = ok ] || fail "/healthz did not answer ok"
if [ -n "$run_as" ]; then
    echo "ok    the exporter runs as ${run_as}"
fi
if [ -n "$unit" ]; then
    echo "ok    the unit ${unit} runs the exporter as $(id -nu "$(ps -o uid= -p "$process" | tr -d ' ')")"
    check zfs_disk_info 1
    check zfs_dataset_mounted 1 "$pool_label" "dataset=\"${pool}/home\""
fi
if [ "$unit" = zpool-status-exporter ]; then
    check_smart
fi
if [ -n "$disks" ]; then
    check_disks
fi

check zpool_status_exporter_build_info 1
# Linux counts processor time in ticks of 10 ms, so it can still be zero.
if [ "$(uname -s)" = Linux ]; then
    check process_cpu_seconds_total any
else
    check process_cpu_seconds_total positive
fi
check_between process_resident_memory_bytes $((resident_kib * 512)) $((resident_kib * 2048))
check_between process_start_time_seconds $((started - 5)) $((answered + 5))
check zfs_exporter_collector_runs_total positive 'collector="pool"'
check zfs_exporter_collector_failures_total 0 'collector="pool"'
check zfs_pool_state 1 "$pool_label" 'state="ONLINE"'
check zfs_pool_size_bytes positive "$pool_label"
check zfs_pool_allocated_bytes positive "$pool_label"
check zfs_pool_free_bytes positive "$pool_label"
check zfs_pool_capacity_ratio any "$pool_label"
check zfs_pool_data_errors 0 "$pool_label"
check zfs_pool_scan_state 1 "$pool_label" 'function="SCRUB"' 'state="FINISHED"'
check zfs_pool_scan_end_time_seconds positive "$pool_label"
check zfs_vdev_state 1 "$pool_label" 'vdev="mirror-0"' 'vdev_type="mirror"' 'state="ONLINE"'
check zfs_vdev_state 1 "$pool_label" "$leaf_label" 'state="ONLINE"'
check zfs_vdev_size_bytes positive "$pool_label" "$leaf_label"
check zfs_vdev_read_errors 0 "$pool_label" "$leaf_label"
check zfs_vdev_trim_state 1 "$pool_label" "$leaf_label" 'state="COMPLETE"'
check zfs_vdev_trim_end_time_seconds positive "$pool_label" "$leaf_label"
check zfs_vdev_trim_trimmed_bytes positive "$pool_label" "$leaf_label"
check zfs_vdev_trim_errors_total 0 "$pool_label" "$leaf_label"
check zfs_pool_block_clone_used_bytes any "$pool_label"
check zfs_pool_block_clone_saved_bytes any "$pool_label"
check zfs_pool_block_clone_ratio positive "$pool_label"
check zfs_pool_read_operations_per_second any "$pool_label"
check zfs_pool_write_bytes_per_second any "$pool_label"
check zfs_vdev_write_operations_per_second any "$pool_label" 'vdev="mirror-0"'
check zfs_pool_latency_histogram_seconds_count positive "$pool_label" 'op="write"' 'queue="disk"'
check zfs_pool_latency_histogram_seconds_sum positive "$pool_label" 'op="write"' 'queue="disk"'
check zfs_pool_latency_histogram_seconds_bucket positive "$pool_label" 'op="write"' 'queue="disk"' 'le="68.719476735"'
check zfs_vdev_latency_histogram_seconds_count positive "$pool_label" "$leaf_label" 'op="write"' 'queue="disk"'
check zfs_arc_size positive
check zfs_arc_c_max positive
check zfs_abd_linear_cnt any
check 'zfs_pool_iostats_[a-z0-9_]+_total' any "$pool_label"
check zfs_dataset_written_bytes_total positive "$pool_label" "$data_label"
check zfs_dataset_writes_total positive "$pool_label" "$data_label"
check zfs_dataset_used_bytes positive "$pool_label" "$data_label" 'type="filesystem"'
check zfs_dataset_available_bytes positive "$pool_label" "$data_label"
check zfs_dataset_compress_ratio positive "$pool_label" "$data_label"
check zfs_dataset_mounted 1 "$pool_label" "$data_label"
check zfs_dataset_snapshots_changed_timestamp_seconds positive "$pool_label" "$data_label"
check zfs_dataset_mounted 0 "$pool_label" "dataset=\"${pool}/locked\""
check zfs_dataset_key_available 0 "$pool_label" "dataset=\"${pool}/locked\""
check zfs_dataset_used_bytes positive "$pool_label" "dataset=\"${pool}/off\""
if grep '^zfs_dataset_mounted{' "$metrics" | grep -q "dataset=\"${pool}/off\""; then
    echo "FAIL  zfs_dataset_mounted is exported for a dataset with canmount=off"
    failed=1
fi

if [ "$failed" -ne 0 ]; then
    show_log >&2
    fail "one or more checks failed"
fi
echo "smoke-test: every check passed"
