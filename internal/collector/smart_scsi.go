package collector

import "strings"

var (
	smartSCSIGrownDefects = gauge("smart_scsi_grown_defects",
		"Defects in the grown defect list of a SCSI or SAS disk, which it found since it was made.", "device")
	smartSCSICorrected = counter("smart_scsi_errors_corrected_total",
		"Errors a SCSI or SAS disk corrected, by operation (read, verify, or write), from its own error counter log.",
		"device", "operation")
	smartSCSIUncorrected = counter("smart_scsi_errors_uncorrected_total",
		"Errors a SCSI or SAS disk could not correct, by operation (read, verify, or write), from its own error counter log.",
		"device", "operation")
)

// smartSCSI holds the smartctl fields that only SCSI and SAS disks have.
type smartSCSI struct {
	ModelName     string   `json:"scsi_model_name"`
	Revision      string   `json:"scsi_revision"`
	LogicalUnitID string   `json:"logical_unit_id"`
	GrownDefects  *float64 `json:"scsi_grown_defect_list"`
	// ErrorCounters has a key for each operation the disk keeps counters of.
	ErrorCounters map[string]struct {
		Corrected   *float64 `json:"total_errors_corrected"`
		Uncorrected *float64 `json:"total_uncorrected_errors"`
	} `json:"scsi_error_counter_log"`
}

// wwn returns the logical unit name without its prefix, as disks report it to
// the operating system.
func (s *smartSCSI) wwn() string { return strings.TrimPrefix(s.LogicalUnitID, "0x") }

func addSCSI(b *batch, device string, s *smartSCSI) {
	if s.GrownDefects != nil {
		b.add(smartSCSIGrownDefects, *s.GrownDefects, device)
	}
	for _, operation := range sortedKeys(s.ErrorCounters) {
		c := s.ErrorCounters[operation]
		if c.Corrected != nil {
			b.add(smartSCSICorrected, *c.Corrected, device, operation)
		}
		if c.Uncorrected != nil {
			b.add(smartSCSIUncorrected, *c.Uncorrected, device, operation)
		}
	}
}
