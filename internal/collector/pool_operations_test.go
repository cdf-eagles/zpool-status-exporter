package collector

import (
	"strings"
	"testing"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// operationsFake answers with a pool captured on FreeBSD with OpenZFS 2.4.2.
// list-clone.json holds two more properties than the exporter asks for.
func operationsFake(t *testing.T, status string) *runner.Fake {
	t.Helper()
	f := freebsdFake(t)
	f.Set(cmdStatus, runner.Response{Stdout: status})
	f.Set(cmdList, runner.Response{Stdout: fixture(t, "freebsd/operations/list-clone.json")})
	return f
}

func collectOperations(t *testing.T, name string) map[string]float64 {
	t.Helper()
	return collect(t, newPoolJob(operationsFake(t, fixture(t, "freebsd/operations/"+name))))
}

func trimKey(name, file, class string, extra ...string) string {
	return vdevKey(name, vdevID{"tank", "/var/tmp/pool/" + file, "file", class, "/var/tmp/pool/" + file, ""}, extra...)
}

func TestTrimStates(t *testing.T) {
	got := collectOperations(t, "status-trim-running.json")
	want(t, got, trimKey("zfs_vdev_trim_state", "b0", "normal", `state="ACTIVE"`), 1)
	want(t, got, trimKey("zfs_vdev_trim_to_trim_bytes", "b0", "normal"), 670737408)
	want(t, got, trimKey("zfs_vdev_trim_trimmed_bytes", "b0", "normal"), 165251072)
	want(t, got, trimKey("zfs_vdev_trim_errors_total", "b0", "normal"), 0)
	absent(t, got, trimKey("zfs_vdev_trim_end_time_seconds", "b0", "normal"))
	want(t, got, trimKey("zfs_vdev_trim_state", "b1", "normal", `state="COMPLETE"`), 1)
	want(t, got, trimKey("zfs_vdev_trim_end_time_seconds", "b1", "normal"), 1797996730)
	want(t, got, trimKey("zfs_vdev_trim_state", "b2", "log", `state="ACTIVE"`), 1)
	if n := count(got, "zfs_vdev_trim_state{"); n != 3 {
		t.Fatalf("trim state series = %d, want one for each of 3 leaf vdevs", n)
	}

	got = collectOperations(t, "status-trim-suspended.json")
	want(t, got, trimKey("zfs_vdev_trim_state", "b0", "normal", `state="SUSPENDED"`), 1)
	absent(t, got, trimKey("zfs_vdev_trim_end_time_seconds", "b0", "normal"))

	got = collectOperations(t, "status-trim-never.json")
	want(t, got, trimKey("zfs_vdev_trim_state", "b0", "normal", `state="UNTRIMMED"`), 1)
	if n := count(got, "zfs_vdev_trim_"); n != 3 {
		t.Fatalf("trim series = %d, want only the state of 3 vdevs that were never trimmed", n)
	}
}

// OpenZFS prints trim_notsup without a trim_state for a device that cannot
// trim (zpool_main.c in 2.3.0 and 2.4.1); no such device was captured.
func TestTrimUnsupported(t *testing.T) {
	s := strings.ReplaceAll(fixture(t, "freebsd/operations/status-trim-never.json"),
		`"trim_state":"UNTRIMMED","trim_notsup":0`, `"trim_notsup":1`)
	if !strings.Contains(s, `"trim_notsup":1`) {
		t.Fatal("the fixture was not changed")
	}
	absent(t, collect(t, newPoolJob(operationsFake(t, s))), "zfs_vdev_trim_")
}

// vdev_trim_restart in OpenZFS restores the state and the time of a finished
// trim after an import, but not its byte counts; no import was captured.
func TestTrimAfterImport(t *testing.T) {
	s := strings.ReplaceAll(fixture(t, "freebsd/operations/status-trim-running.json"),
		`"trimmed":629785088,"to_trim":670737408`, `"trimmed":0,"to_trim":0`)
	if !strings.Contains(s, `"to_trim":0`) {
		t.Fatal("the fixture was not changed")
	}
	got := collect(t, newPoolJob(operationsFake(t, s)))
	want(t, got, trimKey("zfs_vdev_trim_end_time_seconds", "b1", "normal"), 1797996730)
	absent(t, got, trimKey("zfs_vdev_trim_to_trim_bytes", "b1", "normal"))
	absent(t, got, trimKey("zfs_vdev_trim_trimmed_bytes", "b1", "normal"))
}

func TestRaidzExpansion(t *testing.T) {
	got := collectOperations(t, "status-expand-running.json")
	want(t, got, `zfs_pool_raidz_expand_state{pool="tank",state="SCANNING"}`, 1)
	want(t, got, `zfs_pool_raidz_expand_start_time_seconds{pool="tank"}`, 1797996745)
	want(t, got, `zfs_pool_raidz_expand_to_reflow_bytes{pool="tank"}`, 1102013440)
	want(t, got, `zfs_pool_raidz_expand_reflowed_bytes{pool="tank"}`, 0)
	want(t, got, `zfs_pool_raidz_expand_waiting_for_resilver{pool="tank"}`, 0)
	absent(t, got, "zfs_pool_raidz_expand_end_time_seconds{")
	absent(t, got, "zfs_pool_removal_")

	got = collectOperations(t, "status-expand-done.json")
	want(t, got, `zfs_pool_raidz_expand_state{pool="tank",state="FINISHED"}`, 1)
	want(t, got, `zfs_pool_raidz_expand_end_time_seconds{pool="tank"}`, 1797996753)
	want(t, got, `zfs_pool_raidz_expand_reflowed_bytes{pool="tank"}`, 1087485952)
	absent(t, got, "zfs_pool_raidz_expand_to_reflow_bytes{")
}

func TestDeviceRemoval(t *testing.T) {
	got := collectOperations(t, "status-removal-running.json")
	want(t, got, `zfs_pool_removal_state{pool="tank",state="SCANNING"}`, 1)
	want(t, got, `zfs_pool_removal_start_time_seconds{pool="tank"}`, 1797997075)
	want(t, got, `zfs_pool_removal_to_copy_bytes{pool="tank"}`, 629895168)
	want(t, got, `zfs_pool_removal_copied_bytes{pool="tank"}`, 37888)
	absent(t, got, "zfs_pool_removal_end_time_seconds{")
	absent(t, got, "zfs_pool_raidz_expand_")

	got = collectOperations(t, "status-removal-done.json")
	want(t, got, `zfs_pool_removal_state{pool="tank",state="FINISHED"}`, 1)
	want(t, got, `zfs_pool_removal_end_time_seconds{pool="tank"}`, 1797997078)
	want(t, got, `zfs_pool_removal_copied_bytes{pool="tank"}`, 629895168)
	want(t, got, `zfs_pool_removal_mapping_memory_bytes{pool="tank"}`, 1272)
}

func TestOperationsThatNeverRan(t *testing.T) {
	got := collect(t, newPoolJob(operationsFake(t, `{"pools":{"tank":{"name":"tank","state":"ONLINE",`+
		`"raidz_expand_stats":{"state":"NONE","start_time":0},"removal_stats":{"state":"NONE","start_time":0}}}}`)))
	absent(t, got, "zfs_pool_raidz_expand_")
	absent(t, got, "zfs_pool_removal_")
}

func TestBlockCloning(t *testing.T) {
	got := collectOperations(t, "status-trim-never.json")
	want(t, got, `zfs_pool_block_clone_used_bytes{pool="tank"}`, 67108864)
	want(t, got, `zfs_pool_block_clone_saved_bytes{pool="tank"}`, 67108864)
	want(t, got, `zfs_pool_block_clone_ratio{pool="tank"}`, 2)
}
