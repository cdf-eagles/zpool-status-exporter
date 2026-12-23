package collector

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestDatasetFilter(t *testing.T) {
	names := []string{"tank", "tank/build", "tank/build/a", "tank/buildx", "tank/home"}
	cases := []struct {
		name, include, exclude string
		want                   []string
	}{
		{"none", "", "", names},
		{"exclude one dataset and nothing below it", "", "tank/build", []string{"tank", "tank/build/a", "tank/buildx", "tank/home"}},
		{"exclude a tree", "", "tank/build(/.*)?", []string{"tank", "tank/buildx", "tank/home"}},
		{"include a tree", "tank/build(/.*)?", "", []string{"tank/build", "tank/build/a"}},
		{"exclude wins", "tank/build(/.*)?", "tank/build/a", []string{"tank/build"}},
		{"alternatives match whole names", "", "tank/build|tank/home", []string{"tank", "tank/build/a", "tank/buildx"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, err := newDatasetFilter(c.include, c.exclude)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, n := range names {
				if f.keeps(n) {
					got = append(got, n)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestParseKstatGroups(t *testing.T) {
	all, err := parseKstatGroups(strings.Join(KstatGroups(), ","))
	if err != nil || !slices.Equal(all, kstatMiscGroups) {
		t.Fatalf("all = %v, err %v", all, err)
	}
	some, err := parseKstatGroups(" zil,abd, zil")
	if err != nil || !slices.Equal(some, []string{"abdstats", "zil"}) {
		t.Fatalf("some = %v, err %v", some, err)
	}
	none, err := parseKstatGroups("")
	if err != nil || len(none) != 0 {
		t.Fatalf("none = %v, err %v", none, err)
	}
}

// exportedWith gathers one run of every collector over the FreeBSD fixtures.
func exportedWith(t *testing.T, mutate func(*Config)) map[string]float64 {
	t.Helper()
	run := freebsdFake(t)
	cfg := validConfig()
	cfg.Runner, cfg.Platform, cfg.now = run, freebsdPlatform(run), fixedNow
	mutate(&cfg)
	jobs, err := Jobs(cfg)
	if err != nil {
		t.Fatal(err)
	}
	e := NewExporter(discard(), jobs...)
	e.RunOnce(context.Background())
	return gather(t, e)
}

// removed returns the series of all that got lacks, and fails on a series
// that only got has.
func removed(t *testing.T, all, got map[string]float64) []string {
	t.Helper()
	for series := range got {
		if _, ok := all[series]; !ok {
			t.Fatalf("a filter added %s", series)
		}
	}
	var out []string
	for series := range all {
		if _, ok := got[series]; !ok {
			out = append(out, series)
		}
	}
	return out
}

func inDatapoolVM(series string) bool {
	return strings.HasPrefix(series, "zfs_dataset_") &&
		(strings.Contains(series, `dataset="datapool/vm"`) || strings.Contains(series, `dataset="datapool/vm/`))
}

func inOtherDatasets(series string) bool {
	return strings.HasPrefix(series, "zfs_dataset_") && !strings.Contains(series, `dataset="datapool"`)
}

func inOtherKstatGroups(series string) bool {
	return slices.ContainsFunc(KstatGroups(), func(g string) bool {
		return g != "zil" && strings.HasPrefix(series, "zfs_"+g+"_")
	})
}

func isAttributeLimit(series string) bool {
	return strings.HasPrefix(series, "zfs_smart_attribute_worst{") || strings.HasPrefix(series, "zfs_smart_attribute_threshold{")
}

func TestFiltersRemoveOnlyTheirSeries(t *testing.T) {
	all := exportedWith(t, func(*Config) {})
	cases := []struct {
		name   string
		mutate func(*Config)
		mine   func(series string) bool
	}{
		{"exclude", func(c *Config) { c.DatasetExclude = "datapool/vm(/.*)?" }, inDatapoolVM},
		{"include", func(c *Config) { c.DatasetInclude = "datapool" }, inOtherDatasets},
		{"kstat groups", func(c *Config) { c.KstatGroups = "zil" }, inOtherKstatGroups},
		{"attribute limits", func(c *Config) { c.SMARTAttributeLimits = false }, isAttributeLimit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var expected []string
			for series := range all {
				if c.mine(series) {
					expected = append(expected, series)
				}
			}
			got := removed(t, all, exportedWith(t, c.mutate))
			slices.Sort(expected)
			slices.Sort(got)
			if len(expected) == 0 || !slices.Equal(got, expected) {
				t.Fatalf("removed %d series, want %d:\n%v", len(got), len(expected), got)
			}
		})
	}
}
