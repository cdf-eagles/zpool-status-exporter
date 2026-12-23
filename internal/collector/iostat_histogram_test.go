package collector

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

const (
	cmdHistogram      = "zpool iostat -wHp"
	cmdHistogramVdevs = "zpool iostat -wHpv"
)

func fileVdev(class string) vdevInfo { return vdevInfo{VdevType: "file", Class: class} }

// histogramTopology describes the pools of the captured histograms.
func histogramTopology() topology {
	return topology{
		"rpool": {},
		"tank": {
			"mirror-0":          {VdevType: "mirror", Class: "normal"},
			"/var/tmp/disks/b0": fileVdev("normal"),
			"/var/tmp/disks/b1": fileVdev("normal"),
			"/var/tmp/disks/b2": fileVdev("log"),
		},
	}
}

func newHistogramJob(run runner.Runner, topo topology) *iostatHistogramJob {
	cache := &topologyCache{maxAge: time.Hour, now: fixedNow, refresh: func(context.Context) (topology, error) { return topo, nil }}
	return &iostatHistogramJob{run: run, zpool: "zpool", cache: cache}
}

func TestIostatHistogramPools(t *testing.T) {
	run := runner.NewFake(map[string]runner.Response{cmdHistogram: {Stdout: fixture(t, "freebsd/zpool-iostat-histogram.txt")}})
	got := collect(t, newHistogramJob(run, histogramTopology()))

	const name = "zfs_pool_latency_histogram_seconds"
	want(t, got, name+`_count{op="write",pool="tank",queue="total"}`, 3476)
	want(t, got, name+`_bucket{le="+Inf",op="write",pool="tank",queue="total"}`, 3476)
	want(t, got, name+`_bucket{le="1.6383e-05",op="read",pool="rpool",queue="total"}`, 0)
	want(t, got, name+`_bucket{le="6.5535e-05",op="read",pool="rpool",queue="total"}`, 235+1576)
	want(t, got, name+`_bucket{le="6.5535e-05",op="any",pool="rpool",queue="trim"}`, 17+272+1605+1248+71+33+32+3+195)
	want(t, got, name+`_count{op="any",pool="rpool",queue="rebuild"}`, 0)
	absent(t, got, "zfs_vdev_latency_histogram_seconds")
	// 11 columns of 13 bounds, +Inf, the count, and the sum for each pool.
	if n := len(got); n != 2*176 {
		t.Fatalf("series = %d, want %d", n, 2*176)
	}
}

func TestIostatHistogramVdevs(t *testing.T) {
	run := runner.NewFake(map[string]runner.Response{cmdHistogramVdevs: {Stdout: fixture(t, "freebsd/zpool-iostat-histogram-vdevs.txt")}})
	job := newHistogramJob(run, histogramTopology())
	job.vdevs, job.full = true, true
	got := collect(t, job)

	const name = "zfs_pool_latency_histogram_seconds"
	write := `op="write",pool="tank",queue="total"}`
	want(t, got, name+`_bucket{le="1.6383e-05",`+write, 10)
	want(t, got, name+`_bucket{le="3.2767e-05",`+write, 92)
	want(t, got, name+`_bucket{le="0.016777215",`+write, 2096)
	want(t, got, name+`_bucket{le="68.719476735",`+write, 2096)
	// OpenZFS counts every longer wait in its last bucket, so 137 s is no bound.
	absent(t, got, name+`_bucket{le="137`)
	// 5 reads of 32768 to 65535 ns and 4 of 65536 to 131071 ns.
	want(t, got, name+`_sum{op="read",pool="tank",queue="total"}`, (5*49152+4*98304)/1e9)

	log := vdevKey("zfs_vdev_latency_histogram_seconds_count", vdevID{"tank", "/var/tmp/disks/b2", "file", "log", "", ""}, `op="write"`, `queue="disk"`)
	mirror := vdevKey("zfs_vdev_latency_histogram_seconds_count", vdevID{"tank", "mirror-0", "mirror", "normal", "", ""}, `op="write"`, `queue="disk"`)
	if got[log] == 0 || got[mirror] == 0 || got[log] == got[mirror] {
		t.Fatalf("log = %v, mirror = %v", got[log], got[mirror])
	}
	// 11 columns of 36 bounds, +Inf, the count, and the sum for each of 5 rows.
	if n := len(got); n != 5*429 {
		t.Fatalf("series = %d, want %d", n, 5*429)
	}
}

// The coarse and the full buckets hold the same counts at the same bounds.
func TestIostatHistogramBucketsAgree(t *testing.T) {
	run := runner.NewFake(map[string]runner.Response{cmdHistogram: {Stdout: fixture(t, "freebsd/zpool-iostat-histogram.txt")}})
	job := newHistogramJob(run, histogramTopology())
	coarse := collect(t, job)
	job.full = true
	full := collect(t, job)
	for key, value := range coarse {
		want(t, full, key, value)
	}
}

func TestHistogramOverflowBucket(t *testing.T) {
	table := histogramTable{buckets: []histogramBucket{{bound: 1023}, {bound: 2047}}}
	table.buckets[0].counts[0], table.buckets[1].counts[0] = 2, 3
	for _, full := range []bool{false, true} {
		buckets, count, _ := table.histogram(0, full)
		if len(buckets) != 1 || buckets[1023/1e9] != 2 || count != 5 {
			t.Fatalf("full %v: buckets %v, count %d", full, buckets, count)
		}
	}
}

func TestParseIostatHistogramErrors(t *testing.T) {
	row := func(bound string) string { return bound + strings.Repeat("\t0", len(latencyColumns)) + "\n" }
	cases := map[string]struct{ in, want string }{
		"no name":      {row("1"), "before any name"},
		"orphan vdev":  {"mirror-0\n" + row("1"), "before any known pool"},
		"short bucket": {"tank\n1\t2\t3\n", "short bucket"},
		"bad bound":    {"tank\n" + row("1ns"), "invalid syntax"},
		"bad count":    {"tank\n1" + strings.Repeat("\t1.5K", len(latencyColumns)) + "\n", "invalid syntax"},
		"out of order": {"tank\n" + row("3") + row("1"), "out of order"},
		"no buckets":   {"tank\nmirror-0\n" + row("1"), `no buckets for "tank"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseIostatHistograms([]byte(c.in), histogramTopology()); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestIostatHistogramTopology(t *testing.T) {
	run := runner.NewFake(map[string]runner.Response{cmdHistogram: {Stdout: fixture(t, "freebsd/zpool-iostat-histogram.txt")}})
	job := newHistogramJob(run, histogramTopology())
	job.cache.set(topology{"rpool": {}})
	got := collect(t, job)
	want(t, got, `zfs_pool_latency_histogram_seconds_count{op="write",pool="tank",queue="total"}`, 3476)

	job = newHistogramJob(run, topology{"rpool": {}})
	if _, err := job.Collect(t.Context()); !errors.Is(err, errUnknownRow) {
		t.Fatalf("a pool still unknown after a refresh must fail the run: %v", err)
	}
	job.cache = &topologyCache{maxAge: time.Hour, now: fixedNow, refresh: func(context.Context) (topology, error) { return nil, errors.New("down") }}
	if _, err := job.Collect(t.Context()); err == nil || !strings.Contains(err.Error(), "pool topology") {
		t.Fatalf("topology failure: %v", err)
	}
}

func TestIostatHistogramNoPoolsAndFailure(t *testing.T) {
	run := runner.NewFake(map[string]runner.Response{cmdHistogram: {ExitCode: 1, Stderr: "no pools available"}})
	if got := collect(t, newHistogramJob(run, topology{})); len(got) != 0 {
		t.Fatalf("no pools: %v", got)
	}
	if _, err := newHistogramJob(run, histogramTopology()).Collect(t.Context()); err == nil {
		t.Fatal("want zpool error")
	}
}

func TestJobsIostatHistograms(t *testing.T) {
	cases := []struct {
		rows, buckets string
		iostat        bool
		want          *iostatHistogramJob
	}{
		{"", "", true, nil},
		{"off", "full", true, nil},
		{"pool", "coarse", true, &iostatHistogramJob{}},
		{"pool", "full", true, &iostatHistogramJob{full: true}},
		{"vdev", "coarse", true, &iostatHistogramJob{vdevs: true}},
		{"vdev", "full", false, nil},
	}
	for _, c := range cases {
		cfg := validConfig()
		cfg.IOStat, cfg.IOStatHistograms, cfg.IOStatHistogramBuckets = c.iostat, c.rows, c.buckets
		jobs, err := Jobs(cfg)
		if err != nil {
			t.Fatal(err)
		}
		var got *iostatHistogramJob
		for _, j := range jobs {
			if h, ok := j.Job.(*iostatHistogramJob); ok {
				got = h
			}
		}
		if (got == nil) != (c.want == nil) || got != nil && (got.vdevs != c.want.vdevs || got.full != c.want.full) {
			t.Fatalf("%+v: job %+v", c, got)
		}
	}
}
