#!/bin/sh
#
# Start an AlmaLinux virtual machine with two emulated Serial Advanced
# Technology Attachment (SATA) disks and run check-rpm-guest.sh in it. Run from
# the repository's root on an x86_64 Linux host with qemu-system-x86_64,
# qemu-img, genisoimage, curl, gpg, and OpenSSH. Without access to /dev/kvm the
# machine is emulated, which takes far longer.
#
# Usage: check-rpm-vm.sh <9|10> <rpm> [<output-directory>]

set -eu

if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
    echo "usage: $0 <9|10> <rpm> [<output-directory>]" >&2
    exit 64
fi

release=$1
rpm=$2
outdir=${3:-}
port=${CHECK_RPM_VM_PORT:-2222}

# Fingerprints from https://almalinux.org/security/.
case "$release" in
    9)
        image_fingerprint=BF18AC2876178908D6E71267D36CB86CB86B3716
        zfs_release_sha256=4954819e3d50522db0860647e5f093c143e46b3d8eba9a082fe4e5d8bbc0791e
        ;;
    10)
        image_fingerprint=EE6DB7B98F5BF5EDD9DA0DE5DEE5C11CC2A1E572
        zfs_release_sha256=c2527e7d20aaa64cd77f1f1ca86b34123de6b710ab38e8f6a00206918efbc992
        ;;
    *)
        echo "$0: no AlmaLinux ${release}" >&2
        exit 64
        ;;
esac
images="https://repo.almalinux.org/almalinux/${release}/cloud/x86_64/images"
image="AlmaLinux-${release}-GenericCloud-latest.x86_64.qcow2"

work=$(mktemp -d "${TMPDIR:-/tmp}/zse-vm.XXXXXX")
qemu_pid=
cleanup() {
    status=$?
    trap - EXIT
    if [ -n "$qemu_pid" ]; then
        kill "$qemu_pid" 2> /dev/null || true
        wait "$qemu_pid" 2> /dev/null || true
    fi
    if [ "$status" -ne 0 ] && [ -f "${work}/console.log" ]; then
        echo "== the last lines of the console" >&2
        tail -n 40 "${work}/console.log" >&2
    fi
    rm -rf "$work"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

# download <file> <url>
download() {
    download_file=$1
    download_url=$2
    curl -fsSL --retry 3 -o "$download_file" "$download_url"
}

mkdir -m 0700 "${work}/gnupg"
download "${work}/key" "https://repo.almalinux.org/almalinux/RPM-GPG-KEY-AlmaLinux-${release}"
download "${work}/CHECKSUM" "${images}/CHECKSUM"
download "${work}/CHECKSUM.asc" "${images}/CHECKSUM.asc"
gpg --homedir "${work}/gnupg" --batch --quiet --import "${work}/key"
gpg --homedir "${work}/gnupg" --batch --status-fd 1 --verify "${work}/CHECKSUM.asc" "${work}/CHECKSUM" > "${work}/verified" 2> /dev/null || true
grep -q "^\[GNUPG:\] VALIDSIG ${image_fingerprint} " "${work}/verified" || {
    echo "$0: CHECKSUM is not signed by ${image_fingerprint}" >&2
    exit 1
}
download "${work}/${image}" "${images}/${image}"
(cd "$work" && grep "  ${image}\$" CHECKSUM | sha256sum -c -)
download "${work}/zfs-release.rpm" "https://zfsonlinux.org/epel/zfs-release-3-0.el${release}.noarch.rpm"
echo "${zfs_release_sha256}  ${work}/zfs-release.rpm" | sha256sum -c -

ssh-keygen -q -t ed25519 -N '' -f "${work}/id"
cat > "${work}/user-data" << EOT
#cloud-config
disable_root: false
ssh_authorized_keys:
  - $(cat "${work}/id.pub")
EOT
echo "instance-id: zpool-status-exporter" > "${work}/meta-data"
genisoimage -quiet -output "${work}/seed.iso" -volid cidata -rock "${work}/user-data" "${work}/meta-data"
qemu-img create -q -f raw "${work}/disk0" 512M
qemu-img create -q -f raw "${work}/disk1" 512M

# Without bootindex the firmware tries the empty SATA disks and stops there.
qemu-system-x86_64 -machine q35 -accel kvm -accel tcg -cpu max -smp 2 -m 3072 \
    -display none -serial "file:${work}/console.log" -snapshot \
    -drive "file=${work}/${image},if=none,id=root,format=qcow2" \
    -device virtio-blk-pci,drive=root,bootindex=0 \
    -drive "file=${work}/disk0,if=none,id=disk0,format=raw" \
    -device ide-hd,bus=ide.0,drive=disk0,serial=ZSETEST001,wwn=0x5000c50000000001 \
    -drive "file=${work}/disk1,if=none,id=disk1,format=raw" \
    -device ide-hd,bus=ide.1,drive=disk1,serial=ZSETEST002,wwn=0x5000c50000000002 \
    -drive "file=${work}/seed.iso,if=none,id=seed,format=raw,readonly=on" \
    -device ide-cd,bus=ide.2,drive=seed \
    -nic "user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:${port}-:22" &
qemu_pid=$!

cat > "${work}/ssh_config" << EOT
Host vm
    HostName 127.0.0.1
    Port ${port}
    User root
    IdentityFile ${work}/id
    IdentitiesOnly yes
    UserKnownHostsFile ${work}/known_hosts
    StrictHostKeyChecking accept-new
    ConnectTimeout 10
    ServerAliveInterval 15
    LogLevel ERROR
EOT
tries=0
until ssh -F "${work}/ssh_config" vm true 2> /dev/null; do
    tries=$((tries + 1))
    if [ "$tries" -ge 60 ] || ! kill -0 "$qemu_pid" 2> /dev/null; then
        echo "$0: the virtual machine does not answer" >&2
        exit 1
    fi
    sleep 5
done
# cloud-init exits 2 for a recoverable error.
ssh -F "${work}/ssh_config" vm 'cloud-init status --wait; mkdir /root/check'

scp -q -F "${work}/ssh_config" "${work}/zfs-release.rpm" scripts/smoke-test.sh \
    packaging/test/check-rpm-guest.sh vm:/root/check/
scp -q -F "${work}/ssh_config" "$rpm" vm:/root/check/zpool-status-exporter.rpm
status=0
ssh -F "${work}/ssh_config" vm sh /root/check/check-rpm-guest.sh \
    /dev/disk/by-id/ata-QEMU_HARDDISK_ZSETEST001 /dev/disk/by-id/ata-QEMU_HARDDISK_ZSETEST002 || status=$?
if [ -n "$outdir" ]; then
    mkdir -p "$outdir"
    scp -q -r -F "${work}/ssh_config" vm:/root/check/smoke/. "$outdir" || true
fi
[ "$status" -eq 0 ] || exit "$status"
echo "AlmaLinux ${release}: the installed RPM's units passed against a pool on two SATA disks"
