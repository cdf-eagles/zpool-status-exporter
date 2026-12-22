package process

import (
	"encoding/binary"
	"errors"
	"maps"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	testPID      = 4242
	testPageSize = 4096
)

// kinfo lays the values out as struct kinfo_proc in FreeBSD's sys/user.h,
// with other values in the fields next to the ones the collector reads.
func kinfo(pid int32, rssPages, startSec, startUsec int64) []byte {
	b := make([]byte, 1088)
	put32 := func(off int, v int32) { binary.NativeEndian.PutUint32(b[off:], uint32(v)) }
	put64 := func(off int, v int64) { binary.NativeEndian.PutUint64(b[off:], uint64(v)) }
	put32(0, 1088)            // ki_structsize
	put32(72, pid)            // ki_pid
	put32(76, 1)              // ki_ppid
	put64(256, 1_300_000_000) // ki_size
	put64(264, rssPages)      // ki_rssize
	put64(272, 77)            // ki_swrss
	put64(328, 55)            // ki_runtime
	put64(336, startSec)      // ki_start.tv_sec
	put64(344, startUsec)     // ki_start.tv_usec
	put64(352, 99)            // ki_childtime.tv_sec
	return b
}

func fakeCollector(data []byte, err error) *freeBSDCollector {
	return &freeBSDCollector{
		pid:      testPID,
		pageSize: testPageSize,
		sysctl: func(name string, args ...int) ([]byte, error) {
			if name != "kern.proc.pid" || len(args) != 1 || args[0] != testPID {
				return nil, errors.New("unexpected sysctl")
			}
			return data, err
		},
		cpuTime: func() (time.Duration, error) { return 1500 * time.Millisecond, nil },
	}
}

func TestFreeBSDCollector(t *testing.T) {
	got := gather(t, fakeCollector(kinfo(testPID, 5000, 1_790_000_000, 0), nil), "")
	want := map[string]float64{
		"process_cpu_seconds_total":     1.5,
		"process_resident_memory_bytes": 5000 * testPageSize,
		"process_start_time_seconds":    1_790_000_000,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("metrics: %v, want %v", got, want)
	}
}

func TestParseKinfoProcStartFraction(t *testing.T) {
	info, err := parseKinfoProc(kinfo(testPID, 1, 1_790_000_000, 250_000))
	if err != nil {
		t.Fatal(err)
	}
	if info.startSeconds != 1_790_000_000.25 {
		t.Fatalf("start = %f", info.startSeconds)
	}
}

// A failed read is reported and leaves the processor time in place.
func TestFreeBSDCollectorReportsErrors(t *testing.T) {
	wrongSize := kinfo(testPID, 1, 1, 0)
	binary.NativeEndian.PutUint32(wrongSize, 768)
	for name, tc := range map[string]struct {
		data []byte
		err  error
		want string
	}{
		"sysctl fails":    {nil, errors.New("denied"), "sysctl kern.proc.pid.4242: denied"},
		"short answer":    {make([]byte, 768), nil, "768 bytes"},
		"empty answer":    {nil, nil, "0 bytes"},
		"other structure": {wrongSize, nil, "size as 768"},
		"other process":   {kinfo(1, 1, 1, 0), nil, "process 1"},
	} {
		t.Run(name, func(t *testing.T) {
			got := gather(t, fakeCollector(tc.data, tc.err), tc.want)
			if len(got) != 1 || got["process_cpu_seconds_total"] != 1.5 {
				t.Fatalf("metrics: %v", got)
			}
		})
	}
}

func TestFreeBSDCollectorReportsCPUError(t *testing.T) {
	c := fakeCollector(kinfo(testPID, 2, 3, 0), nil)
	c.cpuTime = func() (time.Duration, error) { return 0, errors.New("no usage") }
	got := gather(t, c, "no usage")
	if len(got) != 2 || got["process_resident_memory_bytes"] != 2*testPageSize || got["process_start_time_seconds"] != 3 {
		t.Fatalf("metrics: %v", got)
	}
}

func TestCPUTimeIncreases(t *testing.T) {
	before, err := cpuTime()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		after, err := cpuTime()
		if err != nil {
			t.Fatal(err)
		}
		if after < before {
			t.Fatalf("processor time fell from %s to %s", before, after)
		}
		if after > before {
			return
		}
	}
	t.Fatalf("processor time stayed at %s", before)
}

func TestNewCollectorByOS(t *testing.T) {
	if _, ok := NewCollector("freebsd").(*freeBSDCollector); !ok {
		t.Fatal("FreeBSD must use its own collector")
	}
	if _, ok := NewCollector("linux").(*freeBSDCollector); ok {
		t.Fatal("Linux must keep client_golang's collector")
	}
}

// The collector for the system the tests run on exports the exporter's
// processor time, resident memory, and start time.
func TestNewCollectorLive(t *testing.T) {
	if runtime.GOOS != "freebsd" && runtime.GOOS != "linux" {
		t.Skip("supported on FreeBSD and Linux")
	}
	got := gather(t, NewCollector(runtime.GOOS), "")
	if rss := got["process_resident_memory_bytes"]; rss < 1<<20 || rss > 1<<32 {
		t.Fatalf("resident memory = %f", rss)
	}
	if age := float64(time.Now().Unix()) - got["process_start_time_seconds"]; age < -5 || age > 3600 {
		t.Fatalf("started %f seconds ago", age)
	}
	if _, ok := got["process_cpu_seconds_total"]; !ok {
		t.Fatal("no processor time")
	}
}

// gather returns the value of each metric c exports. An error is expected
// when wantErr is set, and must hold that text.
func gather(t *testing.T, c prometheus.Collector, wantErr string) map[string]float64 {
	t.Helper()
	reg := prometheus.NewRegistry()
	if err := reg.Register(c); err != nil {
		t.Fatal(err)
	}
	families, err := reg.Gather()
	if (err != nil) != (wantErr != "") || (err != nil && !strings.Contains(err.Error(), wantErr)) {
		t.Fatalf("error = %v, want %q", err, wantErr)
	}
	got := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			got[f.GetName()] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
	}
	return got
}
