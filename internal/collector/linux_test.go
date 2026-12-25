package collector

import (
	"strings"
	"testing"
	"time"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// linuxFake answers the commands the collectors run on Linux with output
// captured on a host with OpenZFS 2.4.1 (testdata/linux/README.md).
func linuxFake(t *testing.T) *runner.Fake {
	t.Helper()
	return runner.NewFake(map[string]runner.Response{
		cmdStatus:   {Stdout: fixture(t, "linux/zpool-status.json")},
		cmdList:     {Stdout: fixture(t, "linux/zpool-list.json")},
		cmdIostat:   {Stdout: fixture(t, "linux/zpool-iostat.txt")},
		cmdZfsGet(): {Stdout: fixture(t, "linux/zfs-get.txt")},
		cmdLsblk:    {Stdout: fixture(t, "linux/lsblk.json")},
	})
}

func linuxPoolJob(run runner.Runner) *poolJob {
	return &poolJob{run: run, zpool: "zpool", platform: &LinuxPlatform{Run: run, Paths: testPaths()}, logger: discard()}
}

func TestPoolCollectorLinux(t *testing.T) {
	got := collect(t, linuxPoolJob(linuxFake(t)))
	want(t, got, `zfs_pool_state{pool="tank",state="ONLINE"}`, 1)
	want(t, got, `zfs_pool_size_bytes{pool="tank"}`, 117440512)
	want(t, got, `zfs_pool_allocated_bytes{pool="tank"}`, 8679936)
	want(t, got, `zfs_pool_fragmentation_ratio{pool="tank"}`, 0.09)
	want(t, got, `zfs_pool_capacity_ratio{pool="tank"}`, 0.07)
	want(t, got, `zfs_pool_data_errors{pool="tank"}`, 0)
	want(t, got, `zfs_pool_needs_attention{pool="tank"}`, 0)
	want(t, got, `zfs_pool_scan_state{function="SCRUB",pool="tank",state="FINISHED"}`, 1)
	want(t, got, `zfs_pool_scan_examined_bytes{pool="tank"}`, 8564736)
	want(t, got, vdevKey("zfs_vdev_allocated_bytes", vdevID{"tank", "mirror-0", "mirror", "normal", "", ""}), 8679936)
	want(t, got, vdevKey("zfs_vdev_size_bytes", vdevID{"tank", "/tmp/zse-smoke.fTVxtu/disk1", "file", "normal", "disk1", ""}), 134217728)
	want(t, got, vdevKey("zfs_vdev_state", vdevID{"tank", "/tmp/zse-smoke.fTVxtu/disk1", "file", "normal", "disk1", ""}, `state="ONLINE"`), 1)
}

func TestIostatCollectorLinux(t *testing.T) {
	run := linuxFake(t)
	got := collect(t, &iostatJob{run: run, zpool: "zpool", interval: 10 * time.Second,
		cache: &topologyCache{maxAge: time.Minute, now: fixedNow, refresh: linuxPoolJob(run).topology}})
	want(t, got, `zfs_pool_read_operations_per_second{pool="tank"}`, 76)
	want(t, got, `zfs_pool_write_bytes_per_second{pool="tank"}`, 10854091)
	want(t, got, `zfs_pool_latency_seconds{op="read",pool="tank",queue="total"}`, 0.001405313)
	want(t, got, vdevKey("zfs_vdev_write_operations_per_second", vdevID{"tank", "mirror-0", "mirror", "normal", "", ""}), 675)
	want(t, got, vdevKey("zfs_vdev_read_bytes_per_second", vdevID{"tank", "/tmp/zse-smoke.fTVxtu/disk0", "file", "normal", "disk0", ""}), 4157577)
}

func TestDatasetCollectorLinux(t *testing.T) {
	got := collect(t, &datasetJob{run: linuxFake(t), zfs: "zfs"})
	data := `{dataset="tank/data",pool="tank",type="filesystem"}`
	want(t, got, `zfs_dataset_used_bytes`+data, 8420352)
	want(t, got, `zfs_dataset_available_bytes`+data, 50152448)
	want(t, got, `zfs_dataset_compress_ratio`+data, 1)
	want(t, got, `zfs_dataset_mounted`+data, 1)
	absent(t, got, `zfs_dataset_key_available`)
	if n := count(got, "zfs_dataset_used_bytes{"); n != 2 {
		t.Fatalf("datasets = %d, want 2", n)
	}
}

func TestLinuxDevicesCaptured(t *testing.T) {
	p := &LinuxPlatform{Run: linuxFake(t), Paths: testPaths()}
	m, err := p.Devices(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if d := m.Disks["nvme0n1"]; len(m.Disks) != 1 || d.Model != "MSFT NVMe Accelerator v1.0" || d.WWN != "eui.0000000000000001" {
		t.Fatalf("disks = %+v", m.Disks)
	}
	if dev, disk := m.Resolve("/dev/nvme0n1p13"); dev != "nvme0n1p13" || disk != "nvme0n1" {
		t.Fatalf("Resolve = %s %s", dev, disk)
	}
}

func TestSmartCollectorLinux(t *testing.T) {
	sda := fixture(t, "linux/smartctl-x-sata.json")
	sdb := strings.NewReplacer("/dev/sda", "/dev/sdb", "ZSETEST001", "ZSETEST002").Replace(sda)
	run := runner.NewFake(map[string]runner.Response{
		cmdLsblk: {Stdout: fixture(t, "linux/lsblk-sata.json")},
		cmdScan:  {Stdout: fixture(t, "linux/smartctl-scan-open.txt")},
		"smartctl -j -x -n standby -d sat /dev/sda": {Stdout: sda, ExitCode: 4},
		"smartctl -j -x -n standby -d sat /dev/sdb": {Stdout: sdb, ExitCode: 4},
	})
	j := newSmartJob(run)
	j.platform = &LinuxPlatform{Run: run, Paths: testPaths()}
	got := collect(t, j)
	want(t, got, `zfs_smart_device_info{device="sda",disk="sda",firmware="2.5+",model="QEMU HARDDISK",protocol="ATA",serial="ZSETEST001",wwn="5000c50000000001"}`, 1)
	want(t, got, `zfs_smart_device_up{device="sdb"}`, 1)
	want(t, got, `zfs_smart_healthy{device="sda"}`, 1)
	want(t, got, `zfs_smart_temperature_celsius{device="sda"}`, 31)
	want(t, got, `zfs_smart_power_on_seconds{device="sda"}`, 3600)
	want(t, got, `zfs_smart_attribute_raw_value{attribute="Start_Stop_Count",device="sda",id="4"}`, 100)
}
