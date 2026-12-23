package collector

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

var (
	poolReadOps    = gauge("pool_read_operations_per_second", "Read operations per second over the last interval.", "pool")
	poolWriteOps   = gauge("pool_write_operations_per_second", "Write operations per second over the last interval.", "pool")
	poolReadBytes  = gauge("pool_read_bytes_per_second", "Bytes read per second over the last interval.", "pool")
	poolWriteBytes = gauge("pool_write_bytes_per_second", "Bytes written per second over the last interval.", "pool")
	poolLatency    = gauge("pool_latency_seconds",
		"Average I/O wait over the last interval, by operation and queue.", "pool", "op", "queue")

	vdevReadOps    = gauge("vdev_read_operations_per_second", "Read operations per second over the last interval.", vdevLabels...)
	vdevWriteOps   = gauge("vdev_write_operations_per_second", "Write operations per second over the last interval.", vdevLabels...)
	vdevReadBytes  = gauge("vdev_read_bytes_per_second", "Bytes read per second over the last interval.", vdevLabels...)
	vdevWriteBytes = gauge("vdev_write_bytes_per_second", "Bytes written per second over the last interval.", vdevLabels...)
	vdevLatency    = gauge("vdev_latency_seconds",
		"Average I/O wait over the last interval, by operation and queue.", append(slices.Clone(vdevLabels), "op", "queue")...)

	// The rate metrics follow the operations and bandwidth columns.
	poolRates = [...]*MetricDef{poolReadOps, poolWriteOps, poolReadBytes, poolWriteBytes}
	vdevRates = [...]*MetricDef{vdevReadOps, vdevWriteOps, vdevReadBytes, vdevWriteBytes}
)

// latencyColumns maps zpool iostat -l columns (after the name, capacity,
// operations, and bandwidth columns) to their operation and queue labels.
var latencyColumns = [...]struct{ op, queue string }{
	{"read", "total"}, {"write", "total"},
	{"read", "disk"}, {"write", "disk"},
	{"read", "syncq"}, {"write", "syncq"},
	{"read", "asyncq"}, {"write", "asyncq"},
	{"any", "scrub"}, {"any", "trim"}, {"any", "rebuild"},
}

const (
	iostatFirstRateColumn    = 3
	iostatFirstLatencyColumn = 7
)

type iostatRow struct {
	pool   string
	name   string
	isPool bool
	values []string
}

// errUnknownRow reports an iostat row the topology does not know, such as a
// vdev of a pool imported after the topology was read.
var errUnknownRow = errors.New("zpool iostat: row not in the pool topology")

// place returns the pool that a name printed by zpool iostat belongs to, given
// the pool being read. A name starts a new pool when it is a known pool and is
// not a vdev of the current pool; any other name must be a known vdev of the
// current pool.
func (t topology) place(current, name string) (pool string, isPool bool, err error) {
	_, known := t[name]
	_, inCurrent := t[current][name]
	switch {
	case known && !inCurrent:
		return name, true, nil
	case current == "":
		return "", false, fmt.Errorf("zpool iostat: row %q before any known pool", name)
	case !inCurrent:
		return "", false, fmt.Errorf("%w: %q after pool %q", errUnknownRow, name, current)
	}
	return current, false, nil
}

// iostatLabels returns the labels of a pool or vdev, with room for the op and
// queue labels of a latency.
func (t topology) iostatLabels(pool, name string, isPool bool) []string {
	labels := make([]string, 1, len(vdevLabels)+2)
	labels[0] = pool
	if !isPool {
		info := t[pool][name]
		labels = append(labels, name, info.VdevType, info.Class, info.Device, info.Disk)
	}
	return labels
}

// parseWithTopology parses zpool iostat output, once more with a fresh
// topology when the output holds a row that topo does not know. It returns the
// topology that the rows were placed with.
func parseWithTopology[T any](
	ctx context.Context, cache *topologyCache, topo topology, data []byte, parse func([]byte, topology) ([]T, error),
) ([]T, topology, error) {
	rows, err := parse(data, topo)
	if errors.Is(err, errUnknownRow) {
		if topo, err = cache.forceRefresh(ctx); err != nil {
			return nil, nil, fmt.Errorf("pool topology: %w", err)
		}
		rows, err = parse(data, topo)
	}
	return rows, topo, err
}

// parseIostat splits zpool iostat -Hpvl output into rows tagged with their
// pool.
func parseIostat(data []byte, topo topology) ([]iostatRow, error) {
	var rows []iostatRow
	current := ""
	for line := range lines(data) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < iostatFirstLatencyColumn {
			return nil, fmt.Errorf("zpool iostat: short line %q", line)
		}
		pool, isPool, err := topo.place(current, f[0])
		if err != nil {
			return nil, err
		}
		current = pool
		rows = append(rows, iostatRow{pool: pool, name: f[0], isPool: isPool, values: f[1:]})
	}
	return rows, nil
}

func iostatValue(values []string, column int) (float64, bool) {
	idx := column - 1
	if idx < 0 || idx >= len(values) {
		return 0, false
	}
	v, err := strconv.ParseFloat(values[idx], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// iostatJob samples zpool iostat over one interval per run, so consecutive
// runs cover time continuously.
type iostatJob struct {
	run      runner.Runner
	zpool    string
	interval time.Duration
	cache    *topologyCache
}

func (j *iostatJob) Name() string { return "iostat" }

func (j *iostatJob) seconds() string {
	s := int(j.interval / time.Second)
	if s < 1 {
		s = 1
	}
	return strconv.Itoa(s)
}

func (j *iostatJob) Collect(ctx context.Context) ([]prometheus.Metric, error) {
	topo, err := j.cache.get(ctx)
	if err != nil {
		return nil, fmt.Errorf("pool topology: %w", err)
	}
	res, err := j.run.Run(ctx, j.zpool, "iostat", "-Hpvl", "-y", j.seconds(), "1")
	if err != nil {
		return nil, err
	}
	rows, topo, err := parseWithTopology(ctx, j.cache, topo, res.Stdout, parseIostat)
	if err != nil {
		return nil, err
	}
	var b batch
	b.grow(len(rows) * (len(poolRates) + len(latencyColumns)))
	for _, r := range rows {
		rates, lat := poolRates, poolLatency
		if !r.isPool {
			rates, lat = vdevRates, vdevLatency
		}
		labels := topo.iostatLabels(r.pool, r.name, r.isPool)
		for i, d := range rates {
			if v, ok := iostatValue(r.values, iostatFirstRateColumn+i); ok {
				b.add(d, v, labels...)
			}
		}
		latLabels := labels[:len(labels)+2]
		for i, c := range latencyColumns {
			if v, ok := iostatValue(r.values, iostatFirstLatencyColumn+i); ok {
				latLabels[len(labels)], latLabels[len(labels)+1] = c.op, c.queue
				b.add(lat, v/1e9, latLabels...)
			}
		}
	}
	return b.metrics, b.err()
}
