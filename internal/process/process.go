// Package process exposes the exporter's own processor time, memory, and
// start time as Prometheus metrics.
package process

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// The names and help texts are those of the client_golang process collector.
var (
	cpuDesc = prometheus.NewDesc("process_cpu_seconds_total",
		"Total user and system CPU time spent in seconds.", nil, nil)
	residentDesc = prometheus.NewDesc("process_resident_memory_bytes",
		"Resident memory size in bytes.", nil, nil)
	startDesc = prometheus.NewDesc("process_start_time_seconds",
		"Start time of the process since unix epoch in seconds.", nil, nil)
)

// NewCollector returns the process collector for the operating system goos
// names: client_golang's, except on FreeBSD, where that one exports nothing
// because it reads Linux's procfs.
func NewCollector(goos string) prometheus.Collector {
	if goos != "freebsd" {
		return collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})
	}
	return &freeBSDCollector{
		pid:      os.Getpid(),
		pageSize: os.Getpagesize(),
		sysctl:   sysctlRaw,
		cpuTime:  cpuTime,
	}
}

type freeBSDCollector struct {
	pid      int
	pageSize int
	sysctl   func(name string, args ...int) ([]byte, error)
	cpuTime  func() (time.Duration, error)
}

// Describe implements prometheus.Collector.
func (c *freeBSDCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- cpuDesc
	ch <- residentDesc
	ch <- startDesc
}

// Collect implements prometheus.Collector.
func (c *freeBSDCollector) Collect(ch chan<- prometheus.Metric) {
	if cpu, err := c.cpuTime(); err != nil {
		ch <- prometheus.NewInvalidMetric(cpuDesc, err)
	} else {
		ch <- prometheus.MustNewConstMetric(cpuDesc, prometheus.CounterValue, cpu.Seconds())
	}

	info, err := c.info()
	if err != nil {
		ch <- prometheus.NewInvalidMetric(residentDesc, err)
		return
	}
	ch <- prometheus.MustNewConstMetric(residentDesc, prometheus.GaugeValue,
		float64(info.residentPages)*float64(c.pageSize))
	ch <- prometheus.MustNewConstMetric(startDesc, prometheus.GaugeValue, info.startSeconds)
}

func (c *freeBSDCollector) info() (kinfoProc, error) {
	const name = "kern.proc.pid"
	data, err := c.sysctl(name, c.pid)
	if err != nil {
		return kinfoProc{}, fmt.Errorf("sysctl %s.%d: %w", name, c.pid, err)
	}
	info, err := parseKinfoProc(data)
	if err != nil {
		return kinfoProc{}, fmt.Errorf("sysctl %s.%d: %w", name, c.pid, err)
	}
	if info.pid != c.pid {
		return kinfoProc{}, fmt.Errorf("sysctl %s.%d: answer is for process %d", name, c.pid, info.pid)
	}
	return info, nil
}

// Size and field offsets of struct kinfo_proc in FreeBSD's sys/user.h on
// 64-bit systems.
const (
	kinfoProcSize       = 1088
	kinfoOffsetPID      = 72
	kinfoOffsetResident = 264
	kinfoOffsetStartSec = 336
	kinfoOffsetStartUs  = 344
)

type kinfoProc struct {
	pid           int
	residentPages uint64
	startSeconds  float64
}

func parseKinfoProc(data []byte) (kinfoProc, error) {
	if len(data) != kinfoProcSize {
		return kinfoProc{}, fmt.Errorf("kinfo_proc is %d bytes, not %d", len(data), kinfoProcSize)
	}
	order := binary.NativeEndian
	if size := order.Uint32(data); size != kinfoProcSize {
		return kinfoProc{}, fmt.Errorf("kinfo_proc gives its size as %d, not %d", size, kinfoProcSize)
	}
	return kinfoProc{
		pid:           int(order.Uint32(data[kinfoOffsetPID:])),
		residentPages: order.Uint64(data[kinfoOffsetResident:]),
		startSeconds: float64(order.Uint64(data[kinfoOffsetStartSec:])) +
			float64(order.Uint64(data[kinfoOffsetStartUs:]))/1e6,
	}, nil
}

func cpuTime() (time.Duration, error) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0, fmt.Errorf("getrusage: %w", err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano()), nil
}
