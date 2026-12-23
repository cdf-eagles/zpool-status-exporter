package collector

import (
	"testing"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// collectSCSI runs the SMART collector for one SCSI disk that smartctl
// describes with stdout.
func collectSCSI(t *testing.T, stdout string) map[string]float64 {
	t.Helper()
	f := freebsdFake(t)
	f.Set(cmdScan, runner.Response{Stdout: "/dev/da29 -d scsi # /dev/da29, SCSI device\n"})
	f.Set("smartctl -j -x -n standby -d scsi /dev/da29", runner.Response{Stdout: stdout})
	return collect(t, newSmartJob(f))
}

func TestSmartSAS(t *testing.T) {
	got := collectSCSI(t, fixture(t, "smartctl_exporter/HITACHI_H109060SESUN600G_10.json"))
	want(t, got, `zfs_smart_device_info{device="da29",disk="da29",firmware="A31A",model="HITACHI H109060SESUN600G",protocol="SCSI",serial="REDACTED",wwn="1234567890abcdef"}`, 1)
	want(t, got, `zfs_smart_device_up{device="da29"}`, 1)
	want(t, got, `zfs_smart_healthy{device="da29"}`, 1)
	want(t, got, `zfs_smart_temperature_celsius{device="da29"}`, 26)
	want(t, got, `zfs_smart_power_on_seconds{device="da29"}`, 22364*3600+52*60)
	want(t, got, `zfs_smart_scsi_grown_defects{device="da29"}`, 0)
	for operation, corrected := range map[string]float64{"read": 40247, "verify": 87, "write": 26762907} {
		labels := `{device="da29",operation="` + operation + `"}`
		want(t, got, `zfs_smart_scsi_errors_corrected_total`+labels, corrected)
		want(t, got, `zfs_smart_scsi_errors_uncorrected_total`+labels, 0)
	}
	absent(t, got, `zfs_smart_attribute_`)
	absent(t, got, `zfs_smart_self_test_`)
}

func TestSmartSCSIDefects(t *testing.T) {
	got := collectSCSI(t, fixture(t, "smartctl_exporter/SEAGATE_ST373453LC_26.json"))
	want(t, got, `zfs_smart_scsi_grown_defects{device="da29"}`, 260)
	want(t, got, `zfs_smart_scsi_errors_uncorrected_total{device="da29",operation="read"}`, 1)
	want(t, got, `zfs_smart_scsi_errors_uncorrected_total{device="da29",operation="write"}`, 535)
	absent(t, got, `zfs_smart_scsi_errors_corrected_total{device="da29",operation="verify"}`)
	absent(t, got, `zfs_smart_scsi_errors_uncorrected_total{device="da29",operation="verify"}`)
}

func TestSmartWithoutSCSIFields(t *testing.T) {
	absent(t, collect(t, newSmartJob(freebsdFake(t))), `zfs_smart_scsi_`)
}
