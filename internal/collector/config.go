package collector

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// Config selects collectors and their schedules.
type Config struct {
	Runner   runner.Runner
	Platform Platform
	Paths    Paths
	Logger   *slog.Logger

	Interval        time.Duration
	DatasetInterval time.Duration
	SmartInterval   time.Duration
	Timeout         time.Duration

	Pool     bool
	IOStat   bool
	ARC      bool
	Kstat    bool
	Datasets bool
	SMART    bool

	// IOStatHistograms is off, pool, or vdev, and IOStatHistogramBuckets is
	// coarse or full; empty means the first of each. The iostat collector must
	// be enabled for either to matter.
	IOStatHistograms       string
	IOStatHistogramBuckets string
	// DatasetInclude and DatasetExclude are regular expressions that match a
	// whole dataset name; empty means every dataset and none.
	DatasetInclude string
	DatasetExclude string
	// KstatGroups is a comma-separated list of names from KstatGroups.
	KstatGroups string
	// SMARTAttributeLimits exports the worst and threshold values of ATA
	// SMART attributes.
	SMARTAttributeLimits bool

	now func() time.Time
}

// check fills in the defaults and rejects a configuration that cannot run.
func (cfg *Config) check() error {
	if cfg.Runner == nil {
		return errors.New("collector: no runner")
	}
	if cfg.Platform == nil {
		return errors.New("collector: no platform")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	if cfg.Interval < time.Second {
		return fmt.Errorf("collector: interval %s is shorter than 1s", cfg.Interval)
	}
	if cfg.Interval%time.Second != 0 {
		return fmt.Errorf("collector: interval %s is not a whole number of seconds", cfg.Interval)
	}
	if cfg.DatasetInterval <= 0 || cfg.SmartInterval <= 0 || cfg.Timeout <= 0 {
		return errors.New("collector: intervals and timeout must be positive")
	}
	return nil
}

// Jobs builds the scheduled jobs for the enabled collectors.
func Jobs(cfg Config) ([]ScheduledJob, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	datasets, err := newDatasetFilter(cfg.DatasetInclude, cfg.DatasetExclude)
	if err != nil {
		return nil, err
	}
	kstatGroups, err := parseKstatGroups(cfg.KstatGroups)
	if err != nil {
		return nil, err
	}

	histograms, err := parseHistogramConfig(cfg.IOStatHistograms, cfg.IOStatHistogramBuckets)
	if err != nil {
		return nil, err
	}

	pool := &poolJob{run: cfg.Runner, zpool: cfg.Paths.Zpool, platform: cfg.Platform, logger: cfg.Logger}
	cache := &topologyCache{maxAge: 3 * cfg.Interval, now: cfg.now, refresh: pool.topology}
	pool.cache = cache

	var jobs []ScheduledJob
	if cfg.Pool {
		jobs = append(jobs, ScheduledJob{Job: pool, Interval: cfg.Interval, Timeout: cfg.Timeout})
	}
	if cfg.IOStat {
		jobs = append(jobs, ScheduledJob{
			Job:      &iostatJob{run: cfg.Runner, zpool: cfg.Paths.Zpool, interval: cfg.Interval, cache: cache},
			Interval: cfg.Interval,
			Timeout:  cfg.Interval + cfg.Timeout,
		})
	}
	if cfg.IOStat && histograms.enabled {
		jobs = append(jobs, ScheduledJob{
			Job: &iostatHistogramJob{
				run: cfg.Runner, zpool: cfg.Paths.Zpool, cache: cache, vdevs: histograms.vdevs, full: histograms.full,
			},
			Interval: cfg.Interval,
			Timeout:  cfg.Timeout,
		})
	}
	if cfg.ARC {
		jobs = append(jobs, ScheduledJob{Job: &arcJob{platform: cfg.Platform}, Interval: cfg.Interval, Timeout: cfg.Timeout})
	}
	if cfg.Kstat {
		jobs = append(jobs, ScheduledJob{
			Job:      &kstatJob{platform: cfg.Platform, groups: kstatGroups, datasets: datasets},
			Interval: cfg.Interval,
			Timeout:  cfg.Timeout,
		})
	}
	if cfg.Datasets {
		jobs = append(jobs, ScheduledJob{
			Job:      &datasetJob{run: cfg.Runner, zfs: cfg.Paths.Zfs, datasets: datasets},
			Interval: cfg.DatasetInterval,
			Timeout:  cfg.Timeout,
		})
	}
	if cfg.SMART {
		jobs = append(jobs, ScheduledJob{
			Job: &smartJob{
				run: cfg.Runner, smartctl: cfg.Paths.Smartctl, platform: cfg.Platform,
				cmdTimeout: cfg.Timeout, logger: cfg.Logger, attributeLimits: cfg.SMARTAttributeLimits,
			},
			Interval: cfg.SmartInterval,
			Timeout:  cfg.SmartInterval,
		})
	}
	if len(jobs) == 0 {
		return nil, errors.New("collector: every collector is disabled")
	}
	return jobs, nil
}
