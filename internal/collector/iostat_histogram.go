package collector

import (
	"context"
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

const histogramHelp = "I/O wait since the pool was imported, by operation and queue; the sum is estimated from the middle of each bucket. " +
	"Exported with --collector.iostat.histograms="

var (
	poolLatencyHistogram = histogram("pool_latency_histogram_seconds", histogramHelp+"pool or vdev.", "pool", "op", "queue")
	vdevLatencyHistogram = histogram("vdev_latency_histogram_seconds", histogramHelp+"vdev.",
		append(slices.Clone(vdevLabels), "op", "queue")...)
)

// The coarse buckets are every second one from 2^10-1 ns (1 microsecond) to
// 2^34-1 ns (17 seconds).
const (
	coarseFirstBits = 10
	coarseLastBits  = 34
)

// histogramConfig is the parsed form of the two histogram settings.
type histogramConfig struct {
	enabled bool
	vdevs   bool
	full    bool
}

func parseHistogramConfig(rows, buckets string) (histogramConfig, error) {
	var c histogramConfig
	switch rows {
	case "", "off":
	case "pool":
		c.enabled = true
	case "vdev":
		c.enabled, c.vdevs = true, true
	default:
		return c, fmt.Errorf("collector: iostat histograms %q is not off, pool, or vdev", rows)
	}
	switch buckets {
	case "", "coarse":
	case "full":
		c.full = true
	default:
		return c, fmt.Errorf("collector: iostat histogram buckets %q is not coarse or full", buckets)
	}
	return c, nil
}

// histogramBucket is one line of a table: the operations of each column that
// took at most bound nanoseconds and longer than the line above.
type histogramBucket struct {
	bound  uint64
	counts [len(latencyColumns)]uint64
}

type histogramTable struct {
	pool    string
	name    string
	isPool  bool
	buckets []histogramBucket
}

// parseIostatHistograms reads zpool iostat -wHp output: for each pool or vdev
// its name on a line, then one line per bucket.
func parseIostatHistograms(data []byte, topo topology) ([]histogramTable, error) {
	var tables []histogramTable
	current := ""
	for line := range lines(data) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.Contains(line, "\t") {
			pool, isPool, err := topo.place(current, line)
			if err != nil {
				return nil, err
			}
			current = pool
			tables = append(tables, histogramTable{pool: pool, name: strings.Clone(line), isPool: isPool})
			continue
		}
		if len(tables) == 0 {
			return nil, fmt.Errorf("zpool iostat: bucket %q before any name", line)
		}
		b, err := parseHistogramBucket(line)
		if err != nil {
			return nil, err
		}
		t := &tables[len(tables)-1]
		if n := len(t.buckets); n > 0 && b.bound <= t.buckets[n-1].bound {
			return nil, fmt.Errorf("zpool iostat: bucket %d of %q is out of order", b.bound, t.name)
		}
		t.buckets = append(t.buckets, b)
	}
	for _, t := range tables {
		if len(t.buckets) == 0 {
			return nil, fmt.Errorf("zpool iostat: no buckets for %q", t.name)
		}
	}
	return tables, nil
}

func parseHistogramBucket(line string) (histogramBucket, error) {
	var b histogramBucket
	f := strings.Split(line, "\t")
	if len(f) <= len(latencyColumns) {
		return b, fmt.Errorf("zpool iostat: short bucket %q", line)
	}
	var errs [1 + len(latencyColumns)]error
	b.bound, errs[0] = strconv.ParseUint(f[0], 10, 64)
	for i := range b.counts {
		b.counts[i], errs[i+1] = strconv.ParseUint(f[i+1], 10, 64)
	}
	if err := errors.Join(errs[:]...); err != nil {
		return b, fmt.Errorf("zpool iostat: bucket %q: %w", line, err)
	}
	return b, nil
}

// isCoarse reports whether a bound of 2^n-1 nanoseconds is one of the coarse
// buckets.
func isCoarse(bound uint64) bool {
	n := bits.Len64(bound)
	return n >= coarseFirstBits && n <= coarseLastBits && n%2 == 0
}

// histogram returns the cumulative buckets of one column in seconds, its
// count, and its estimated sum. OpenZFS counts every longer wait in the last
// bucket, so that one has no bound of its own and shows in the count only.
func (t *histogramTable) histogram(column int, full bool) (buckets map[float64]uint64, count uint64, sum float64) {
	buckets = make(map[float64]uint64, len(t.buckets))
	lower := uint64(0)
	for i, b := range t.buckets {
		n := b.counts[column]
		count += n
		sum += float64(n) * (float64(lower) + float64(b.bound) + 1) / 2
		lower = b.bound + 1
		if i < len(t.buckets)-1 && (full || isCoarse(b.bound)) {
			buckets[float64(b.bound)/1e9] = count
		}
	}
	return buckets, count, sum / 1e9
}

// iostatHistogramJob exports the latency histograms that OpenZFS keeps since
// a pool was imported.
type iostatHistogramJob struct {
	run   runner.Runner
	zpool string
	cache *topologyCache
	vdevs bool
	full  bool
}

func (j *iostatHistogramJob) Name() string { return "iostat_histograms" }

func (j *iostatHistogramJob) Collect(ctx context.Context) ([]prometheus.Metric, error) {
	topo, err := j.cache.get(ctx)
	if err != nil {
		return nil, fmt.Errorf("pool topology: %w", err)
	}
	if len(topo) == 0 {
		// zpool iostat fails when there is no pool.
		return nil, nil
	}
	flags := "-wHp"
	if j.vdevs {
		flags = "-wHpv"
	}
	res, err := j.run.Run(ctx, j.zpool, "iostat", flags)
	if err != nil {
		return nil, err
	}
	tables, topo, err := parseWithTopology(ctx, j.cache, topo, res.Stdout, parseIostatHistograms)
	if err != nil {
		return nil, err
	}
	var b batch
	b.grow(len(tables) * len(latencyColumns))
	for i := range tables {
		t := &tables[i]
		d := poolLatencyHistogram
		if !t.isPool {
			d = vdevLatencyHistogram
		}
		labels := topo.iostatLabels(t.pool, t.name, t.isPool)
		for column, c := range latencyColumns {
			buckets, count, sum := t.histogram(column, j.full)
			b.addHistogram(d, count, sum, buckets, append(labels, c.op, c.queue)...)
		}
	}
	return b.metrics, b.err()
}
