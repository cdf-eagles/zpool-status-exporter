package collector

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// benchRunner answers commands from memory without copying the output.
type benchRunner map[string]runner.Result

func (r benchRunner) Run(_ context.Context, name string, args ...string) (runner.Result, error) {
	res, ok := r[name+" "+strings.Join(args, " ")]
	if !ok {
		return runner.Result{ExitCode: -1}, &runner.ExitError{Name: name, Code: -1}
	}
	if res.ExitCode != 0 {
		return res, &runner.ExitError{Name: name, Code: res.ExitCode}
	}
	return res, nil
}

func freebsdBenchRunner(b *testing.B) benchRunner {
	b.Helper()
	run := benchRunner{}
	for cmdline, r := range freebsdFake(b).Responses {
		run[cmdline] = runner.Result{Stdout: []byte(r.Stdout), ExitCode: r.ExitCode}
	}
	return run
}

func benchJobs(b *testing.B) []ScheduledJob {
	b.Helper()
	run := freebsdBenchRunner(b)
	jobs, err := Jobs(Config{
		Runner: run, Platform: freebsdPlatform(run), Paths: testPaths(),
		Interval: 10 * time.Second, DatasetInterval: time.Minute, SmartInterval: time.Minute, Timeout: time.Second,
		Pool: true, IOStat: true, ARC: true, Kstat: true, Datasets: true, SMART: true,
		KstatGroups: strings.Join(KstatGroups(), ","), SMARTAttributeLimits: true,
	})
	if err != nil {
		b.Fatal(err)
	}
	return jobs
}

// BenchmarkCollect runs each collector over the FreeBSD fixtures.
func BenchmarkCollect(b *testing.B) {
	ctx := context.Background()
	for _, j := range benchJobs(b) {
		b.Run(j.Job.Name(), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				metrics, err := j.Job.Collect(ctx)
				if err != nil || len(metrics) == 0 {
					b.Fatalf("%d metrics, err %v", len(metrics), err)
				}
			}
		})
	}
}

// BenchmarkCollectAll runs every collector once per iteration, as the
// background schedules do.
func BenchmarkCollectAll(b *testing.B) {
	ctx := context.Background()
	e := NewExporter(nil, benchJobs(b)...)
	b.ReportAllocs()
	for b.Loop() {
		e.RunOnce(ctx)
	}
}

// BenchmarkScrape gathers the collected metrics through a registry, as one
// scrape of /metrics does before encoding.
func BenchmarkScrape(b *testing.B) {
	e := NewExporter(nil, benchJobs(b)...)
	e.RunOnce(context.Background())
	reg := prometheus.NewRegistry()
	reg.MustRegister(e)
	b.ReportAllocs()
	for b.Loop() {
		families, err := reg.Gather()
		if err != nil || len(families) == 0 {
			b.Fatalf("%d families, err %v", len(families), err)
		}
	}
}

// BenchmarkParse measures the text and JSON parsers on their own.
func BenchmarkParse(b *testing.B) {
	status := []byte(fixture(b, "freebsd/zpool-status.json"))
	list := []byte(fixture(b, "freebsd/zpool-list.json"))
	kstat := []byte(fixture(b, "freebsd/sysctl-kstat-zfs.txt"))
	zfsGet := []byte(fixture(b, "freebsd/zfs-get.txt"))
	geom := []byte(fixture(b, "freebsd/geom-disk-list.txt"))
	procKstat := []byte(fixture(b, "linux/kstat/arcstats"))

	parsers := []struct {
		name  string
		parse func() error
	}{
		{"status", func() error { _, err := parseStatus(status); return err }},
		{"list", func() error { return parseListAndVdevs(list) }},
		{"sysctl", func() error { return notEmpty(len(parseSysctlKstats(kstat).Misc)) }},
		{"zfsget", func() error { return notEmpty(len(parseZfsGet(zfsGet))) }},
		{"geom", func() error { return notEmpty(len(parseGeomDiskList(geom))) }},
		{"prockstat", func() error { _, _, err := parseProcKstat(procKstat); return err }},
	}
	for _, p := range parsers {
		b.Run(p.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := p.parse(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func parseListAndVdevs(data []byte) error {
	ls, err := parseList(data)
	if err != nil {
		return err
	}
	for _, p := range ls.Pools {
		if err := listVdevFrag(p.Vdevs, map[string]flexNum{}); err != nil {
			return err
		}
	}
	return nil
}

func notEmpty(n int) error {
	if n == 0 {
		return errors.New("the parser returned nothing")
	}
	return nil
}
