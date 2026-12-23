package collector

import (
	"context"
	"testing"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

func TestDatasetCollectorFreeBSD(t *testing.T) {
	got := collect(t, &datasetJob{run: freebsdFake(t), zfs: "zfs"})
	vol := `{dataset="datapool/authentik/disk0",pool="datapool",type="volume"}`
	want(t, got, `zfs_dataset_used_bytes`+vol, 1916928)
	want(t, got, `zfs_dataset_compress_ratio`+vol, 4.34)
	want(t, got, `zfs_dataset_volume_size_bytes`+vol, 5368709120)
	fs := `{dataset="datapool",pool="datapool",type="filesystem"}`
	want(t, got, `zfs_dataset_used_bytes`+fs, 1478601367552)
	want(t, got, `zfs_dataset_available_bytes`+fs, 452296658944)
	want(t, got, `zfs_dataset_quota_bytes`+fs, 0)
	absent(t, got, `zfs_dataset_volume_size_bytes{dataset="datapool",`)
	if n := count(got, "zfs_dataset_used_bytes{"); n != 89 {
		t.Fatalf("datasets = %d, want 89", n)
	}
}

func TestDatasetState(t *testing.T) {
	f := runner.NewFake(map[string]runner.Response{cmdZfsGet(): {Stdout: fixture(t, "freebsd/zfs-get-state.txt")}})
	got := collect(t, &datasetJob{run: f, zfs: "zfs"})
	cases := []struct {
		dataset, typ       string
		key, mounted, snap float64 // -1 where the series must be absent
	}{
		{"tank", "filesystem", -1, 1, -1},
		{"tank/plain", "filesystem", -1, 1, 1797997060},
		{"tank/nosnap", "filesystem", -1, 1, -1},
		{"tank/emptied", "filesystem", -1, 1, 1797997062},
		{"tank/notmounted", "filesystem", -1, 0, -1},
		{"tank/noauto", "filesystem", -1, -1, -1},
		{"tank/off", "filesystem", -1, -1, -1},
		{"tank/none", "filesystem", -1, -1, -1},
		{"tank/legacy", "filesystem", -1, -1, -1},
		{"tank/unlocked", "filesystem", 1, 1, -1},
		{"tank/locked", "filesystem", 0, 0, -1},
		{"tank/locked/child", "filesystem", 0, 0, -1},
		{"tank/locked/volume", "volume", 0, -1, -1},
		{"tank/volume", "volume", -1, -1, -1},
	}
	for _, c := range cases {
		labels := `{dataset="` + c.dataset + `",pool="tank",type="` + c.typ + `"}`
		for name, value := range map[string]float64{
			"zfs_dataset_key_available":                       c.key,
			"zfs_dataset_mounted":                             c.mounted,
			"zfs_dataset_snapshots_changed_timestamp_seconds": c.snap,
		} {
			if value < 0 {
				absent(t, got, name+labels)
			} else {
				want(t, got, name+labels, value)
			}
		}
	}
	if n := count(got, "zfs_dataset_used_bytes{"); n != len(cases) {
		t.Fatalf("datasets = %d, want %d", n, len(cases))
	}
}

func TestDatasetCollectorErrors(t *testing.T) {
	f := runner.NewFake(map[string]runner.Response{cmdZfsGet(): {ExitCode: 1}})
	if _, err := (&datasetJob{run: f, zfs: "zfs"}).Collect(context.Background()); err == nil {
		t.Fatal("want error")
	}
	f.Set(cmdZfsGet(), runner.Response{Stdout: "short\nx\ty\n"})
	metrics, err := (&datasetJob{run: f, zfs: "zfs"}).Collect(context.Background())
	if err != nil || len(metrics) != 0 {
		t.Fatalf("malformed lines must be skipped: %d %v", len(metrics), err)
	}
}

func TestParseFlex(t *testing.T) {
	cases := map[string]flexNum{
		"1.62": {1.62, true}, "1.62x": {1.62, true}, "-": {}, "": {}, "abc": {},
	}
	for in, w := range cases {
		if got := parseFlex(in); got != w {
			t.Fatalf("parseFlex(%q) = %+v, want %+v", in, got, w)
		}
	}
	if got := parseFlex("\t7\n"); got != (flexNum{7, true}) {
		t.Fatalf("padded number = %+v", got)
	}
	var f flexNum
	for in, w := range map[string]flexNum{`5`: {5, true}, `"2.5"`: {2.5, true}, `"-"`: {}, `null`: {}, `true`: {}} {
		if err := f.UnmarshalJSON([]byte(in)); err != nil || f != w {
			t.Fatalf("UnmarshalJSON(%s) = %+v %v", in, f, err)
		}
	}
	if err := f.UnmarshalJSON([]byte(`"unterminated`)); err == nil {
		t.Fatal("broken string must fail")
	}
}
