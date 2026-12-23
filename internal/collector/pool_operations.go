package collector

import "slices"

var (
	trimState = gauge("vdev_trim_state",
		"State of the last manual trim of a leaf vdev; always 1. The trim series are absent for a device that cannot trim.",
		append(slices.Clone(vdevLabels), "state")...)
	trimEnd     = gauge("vdev_trim_end_time_seconds", "Unix time the last manual trim finished; absent unless it finished.", vdevLabels...)
	trimTotal   = gauge("vdev_trim_to_trim_bytes", "Bytes the current or last manual trim has to trim; absent after a finished trim once the pool is imported again.", vdevLabels...)
	trimTrimmed = gauge("vdev_trim_trimmed_bytes",
		"Bytes trimmed by the current or last manual trim; can stay below the bytes to trim. Absent with them.", vdevLabels...)
	trimErrors = counter("vdev_trim_errors_total",
		"Trim errors since the pool was imported, automatic trims included; absent before the first manual trim.", vdevLabels...)

	expandMetrics = operationMetrics{
		state: gauge("pool_raidz_expand_state", "State of the current or last RAID-Z expansion; always 1.", "pool", "state"),
		start: gauge("pool_raidz_expand_start_time_seconds", "Unix time the current or last RAID-Z expansion started.", "pool"),
		end:   gauge("pool_raidz_expand_end_time_seconds", "Unix time the last RAID-Z expansion finished; absent unless it finished.", "pool"),
		total: gauge("pool_raidz_expand_to_reflow_bytes", "Bytes the running RAID-Z expansion has to copy; absent when it finished.", "pool"),
		done: gauge("pool_raidz_expand_reflowed_bytes",
			"Bytes copied by the current or last RAID-Z expansion.", "pool"),
	}
	expandWaiting = gauge("pool_raidz_expand_waiting_for_resilver",
		"Whether the RAID-Z expansion is paused until a resilver ends or errors are cleared (1) or not (0).", "pool")

	removalMetrics = operationMetrics{
		state: gauge("pool_removal_state", "State of the current or last device removal; always 1.", "pool", "state"),
		start: gauge("pool_removal_start_time_seconds", "Unix time the current or last device removal started.", "pool"),
		end:   gauge("pool_removal_end_time_seconds", "Unix time the last device removal finished; absent unless it finished.", "pool"),
		total: gauge("pool_removal_to_copy_bytes", "Bytes the current or last device removal has to copy.", "pool"),
		done:  gauge("pool_removal_copied_bytes", "Bytes copied by the current or last device removal.", "pool"),
	}
	removalMemory = gauge("pool_removal_mapping_memory_bytes", "Memory that holds the mappings of removed devices.", "pool")

	cloneUsed  = gauge("pool_block_clone_used_bytes", "Space used by cloned blocks.", "pool")
	cloneSaved = gauge("pool_block_clone_saved_bytes", "Space saved by block cloning.", "pool")
	cloneRatio = gauge("pool_block_clone_ratio", "Space the cloned blocks would need without cloning, divided by the space they use.", "pool")
)

const (
	stateFinished = "FINISHED"
	trimComplete  = "COMPLETE"
)

// operationMetrics describes a pool operation that copies data and ends.
type operationMetrics struct {
	state, start, end, total, done *MetricDef
}

// vdevTrim is the part of a leaf vdev that zpool status -t adds. A device
// that cannot trim has no state.
type vdevTrim struct {
	State   string  `json:"trim_state"`
	Time    flexNum `json:"trim_time"`
	Total   flexNum `json:"to_trim"`
	Trimmed flexNum `json:"trimmed"`
	Errors  flexNum `json:"trim_errors"`
}

type raidzExpandStats struct {
	State     string  `json:"state"`
	StartTime flexNum `json:"start_time"`
	EndTime   flexNum `json:"end_time"`
	ToReflow  flexNum `json:"to_reflow"`
	Reflowed  flexNum `json:"reflowed"`
	Waiting   flexNum `json:"waiting_for_resilver"`
}

type removalStats struct {
	State         string  `json:"state"`
	StartTime     flexNum `json:"start_time"`
	EndTime       flexNum `json:"end_time"`
	ToCopy        flexNum `json:"to_copy"`
	Copied        flexNum `json:"copied"`
	MappingMemory flexNum `json:"mapping_memory"`
}

func (m operationMetrics) emit(b *batch, pool, state string, start, end, total, done flexNum) {
	b.add(m.state, 1, pool, state)
	b.addNum(m.start, start, pool)
	if state == stateFinished {
		b.addNum(m.end, end, pool)
	}
	b.addNum(m.total, total, pool)
	b.addNum(m.done, done, pool)
}

// hasRun reports whether the state is one of an operation; OpenZFS prints NONE
// for one that never ran.
func hasRun(state string) bool { return state != "" && state != "NONE" }

func emitOperations(b *batch, pool string, p statusPool, props listPoolProps) {
	if e := p.RaidzExpand; e != nil && hasRun(e.State) {
		total := e.ToReflow
		if e.State == stateFinished {
			// OpenZFS reports the space in use now, not what was copied.
			total = flexNum{}
		}
		expandMetrics.emit(b, pool, e.State, e.StartTime, e.EndTime, total, e.Reflowed)
		b.addNum(expandWaiting, e.Waiting, pool)
	}
	if r := p.Removal; r != nil && hasRun(r.State) {
		removalMetrics.emit(b, pool, r.State, r.StartTime, r.EndTime, r.ToCopy, r.Copied)
		b.addNum(removalMemory, r.MappingMemory, pool)
	}
	b.addNum(cloneUsed, props.CloneUsed.Value, pool)
	b.addNum(cloneSaved, props.CloneSaved.Value, pool)
	b.addNum(cloneRatio, props.CloneRatio.Value, pool)
}

func emitTrim(b *batch, t vdevTrim, labels []string) {
	if t.State == "" {
		return
	}
	b.add(trimState, 1, append(slices.Clone(labels), t.State)...)
	if t.State == trimComplete {
		b.addNum(trimEnd, t.Time, labels...)
	}
	b.addNum(trimErrors, t.Errors, labels...)
	// After an import OpenZFS reports a finished trim with both counts at 0.
	if t.Total.Value > 0 {
		b.addNum(trimTotal, t.Total, labels...)
		b.addNum(trimTrimmed, t.Trimmed, labels...)
	}
}
