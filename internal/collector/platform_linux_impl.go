package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// LinuxPlatform reads devices from lsblk(8) and kernel statistics from the
// Solaris Porting Layer (SPL) kstat files under /proc/spl/kstat/zfs.
type LinuxPlatform struct {
	Run   runner.Runner
	Paths Paths
	// KstatFS is the kstat directory; nil means os.DirFS(Paths.Kstat).
	KstatFS fs.FS
	// EvalSymlinks resolves vdev paths such as /dev/disk/by-id/...; nil
	// means filepath.EvalSymlinks.
	EvalSymlinks func(string) (string, error)
}

// Name implements Platform.
func (p *LinuxPlatform) Name() string { return "linux" }

type lsblkOutput struct {
	BlockDevices []lsblkDevice `json:"blockdevices"`
}

type lsblkDevice struct {
	Name     string        `json:"name"`
	PKName   *string       `json:"pkname"`
	Type     string        `json:"type"`
	Model    *string       `json:"model"`
	Serial   *string       `json:"serial"`
	WWN      *string       `json:"wwn"`
	Children []lsblkDevice `json:"children"`
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// Devices implements Platform.
func (p *LinuxPlatform) Devices(ctx context.Context) (DeviceMap, error) {
	res, err := p.Run.Run(ctx, p.Paths.Lsblk, "-J", "-p", "-o", "NAME,PKNAME,TYPE,MODEL,SERIAL,WWN")
	if err != nil {
		return DeviceMap{}, err
	}
	var out lsblkOutput
	if err := json.Unmarshal(res.Stdout, &out); err != nil {
		return DeviceMap{}, fmt.Errorf("parse lsblk JSON: %w", err)
	}
	disks, parents := map[string]Disk{}, map[string]string{}
	addBlockDevices(out.BlockDevices, disks, parents)
	eval := p.EvalSymlinks
	if eval == nil {
		eval = filepath.EvalSymlinks
	}
	return DeviceMap{Disks: disks, resolve: func(vdevPath string) (string, string) {
		if resolved, err := eval(vdevPath); err == nil {
			vdevPath = resolved
		}
		dev := path.Base(vdevPath)
		if _, ok := disks[dev]; ok {
			return dev, dev
		}
		if _, ok := disks[parents[dev]]; ok {
			return dev, parents[dev]
		}
		return dev, ""
	}}, nil
}

// addBlockDevices adds the disks below devs, and the parent of each device.
func addBlockDevices(devs []lsblkDevice, disks map[string]Disk, parents map[string]string) {
	for _, d := range devs {
		base := path.Base(d.Name)
		if d.Type == "disk" {
			disks[base] = Disk{
				Name:   base,
				Model:  deref(d.Model),
				Serial: deref(d.Serial),
				WWN:    strings.TrimPrefix(strings.ToLower(deref(d.WWN)), "0x"),
			}
		}
		if pk := deref(d.PKName); pk != "" {
			parents[base] = path.Base(pk)
		}
		addBlockDevices(d.Children, disks, parents)
	}
}

func (p *LinuxPlatform) kstatFS() fs.FS {
	if p.KstatFS != nil {
		return p.KstatFS
	}
	return osDirFS(p.Paths.Kstat)
}

// ARC implements Platform.
func (p *LinuxPlatform) ARC(context.Context) (KstatSnapshot, error) {
	data, err := fs.ReadFile(p.kstatFS(), "arcstats")
	if err != nil {
		return KstatSnapshot{}, fmt.Errorf("read arcstats: %w", err)
	}
	stats, _, err := parseProcKstat(data)
	if err != nil {
		return KstatSnapshot{}, fmt.Errorf("arcstats: %w", err)
	}
	return KstatSnapshot{Misc: map[string]map[string]float64{"arcstats": stats}}, nil
}

// Kstats implements Platform.
func (p *LinuxPlatform) Kstats(context.Context) (KstatSnapshot, error) {
	fsys := p.kstatFS()
	snap := KstatSnapshot{Misc: map[string]map[string]float64{}}
	for _, group := range kstatMiscGroups {
		data, err := fs.ReadFile(fsys, group)
		if err != nil {
			continue
		}
		stats, _, err := parseProcKstat(data)
		if err != nil {
			return snap, fmt.Errorf("%s: %w", group, err)
		}
		snap.Misc[group] = stats
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return snap, fmt.Errorf("read kstat directory: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pk, err := readPoolKstats(fsys, e.Name())
		if err != nil {
			return snap, err
		}
		if len(pk.IOStats) > 0 || len(pk.Datasets) > 0 {
			snap.Pools = append(snap.Pools, pk)
		}
	}
	return snap, nil
}

// readPoolKstats reads the I/O statistics and the datasets of one pool.
func readPoolKstats(fsys fs.FS, pool string) (PoolKstats, error) {
	pk := PoolKstats{Pool: pool, IOStats: map[string]float64{}}
	if data, err := fs.ReadFile(fsys, pool+"/iostats"); err == nil {
		if stats, _, err := parseProcKstat(data); err == nil {
			pk.IOStats = stats
		}
	}
	files, err := fs.ReadDir(fsys, pool)
	if err != nil {
		return pk, fmt.Errorf("read %s: %w", pool, err)
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasPrefix(f.Name(), "objset-") {
			continue
		}
		if ds, ok := readObjset(fsys, pool+"/"+f.Name()); ok {
			pk.Datasets = append(pk.Datasets, ds)
		}
	}
	return pk, nil
}

// readObjset reads the counters of one dataset; ok is false for a file that
// cannot be read or names no dataset.
func readObjset(fsys fs.FS, name string) (ds DatasetKstats, ok bool) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return ds, false
	}
	stats, strs, err := parseProcKstat(data)
	if err != nil || strs["dataset_name"] == "" {
		return ds, false
	}
	return DatasetKstats{Name: strings.Clone(strs["dataset_name"]), Stats: stats}, true
}

// kstatTypeString is the SPL kstat data type for character strings.
const kstatTypeString = 7

// parseProcKstat parses an SPL kstat file: a header line, a "name type data"
// line, then one statistic per line.
func parseProcKstat(data []byte) (map[string]float64, map[string]string, error) {
	nums := map[string]float64{}
	strs := map[string]string{}
	first, seenHeader := true, false
	for line := range lines(data) {
		if first {
			first = false
			continue
		}
		f := strings.Fields(line)
		if !seenHeader {
			if len(f) == 3 && f[0] == "name" && f[1] == "type" && f[2] == "data" {
				seenHeader = true
			}
			continue
		}
		addProcStat(f, nums, strs)
	}
	if !seenHeader {
		return nil, nil, fmt.Errorf("no %q header line", "name type data")
	}
	return nums, strs, nil
}

// addProcStat adds the statistic of one line, split into its fields.
func addProcStat(f []string, nums map[string]float64, strs map[string]string) {
	if len(f) < 2 {
		return
	}
	typ, err := strconv.Atoi(f[1])
	if err != nil {
		return
	}
	if typ == kstatTypeString {
		strs[f[0]] = strings.Join(f[2:], " ")
	} else if len(f) == 3 {
		if v, err := strconv.ParseFloat(f[2], 64); err == nil {
			nums[f[0]] = v
		}
	}
}
