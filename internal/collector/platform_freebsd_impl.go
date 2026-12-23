package collector

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/cdf-eagles/zpool-status-exporter/internal/runner"
)

// FreeBSDPlatform reads devices from glabel(8) and geom(8) and kernel
// statistics from sysctl(8).
type FreeBSDPlatform struct {
	Run   runner.Runner
	Paths Paths
}

// Name implements Platform.
func (p *FreeBSDPlatform) Name() string { return "freebsd" }

// Devices implements Platform.
func (p *FreeBSDPlatform) Devices(ctx context.Context) (DeviceMap, error) {
	res, err := p.Run.Run(ctx, p.Paths.Geom, "disk", "list")
	if err != nil {
		return DeviceMap{}, err
	}
	disks := parseGeomDiskList(res.Stdout)
	labels := map[string]string{}
	res, err = p.Run.Run(ctx, p.Paths.Glabel, "status")
	if err == nil {
		labels = parseGlabelStatus(res.Stdout)
	}
	m := DeviceMap{Disks: disks, resolve: func(vdevPath string) (string, string) {
		dev := strings.TrimPrefix(vdevPath, "/dev/")
		suffix := ""
		for _, s := range []string{".eli", ".nop"} {
			if strings.HasSuffix(dev, s) {
				suffix = s
				dev = strings.TrimSuffix(dev, s)
				break
			}
		}
		if provider, ok := labels[dev]; ok {
			dev = provider
		}
		return dev + suffix, diskOf(dev, disks)
	}}
	if err != nil {
		return m, fmt.Errorf("glabel status: %w", err)
	}
	return m, nil
}

func parseGlabelStatus(data []byte) map[string]string {
	labels := map[string]string{}
	for line := range lines(data) {
		f := strings.Fields(line)
		if len(f) < 3 || (f[0] == "Name" && f[1] == "Status") {
			continue
		}
		labels[f[0]] = f[len(f)-1]
	}
	return labels
}

func parseGeomDiskList(data []byte) map[string]Disk {
	disks := map[string]Disk{}
	var cur *Disk
	flush := func() {
		if cur != nil && cur.Name != "" {
			disks[cur.Name] = *cur
		}
	}
	for line := range lines(data) {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "(null)" {
			value = ""
		}
		if key == "Geom name" {
			flush()
			cur = &Disk{Name: value}
		} else if cur != nil {
			cur.setGeomField(key, value)
		}
	}
	flush()
	return disks
}

func (d *Disk) setGeomField(key, value string) {
	switch key {
	case "descr":
		d.Model = value
	case "ident":
		d.Serial = value
	case "lunid":
		d.WWN = strings.ToLower(value)
	}
}

// ARC implements Platform.
func (p *FreeBSDPlatform) ARC(ctx context.Context) (KstatSnapshot, error) {
	res, err := p.Run.Run(ctx, p.Paths.Sysctl, "-q", "kstat.zfs.misc.arcstats")
	if err != nil {
		return KstatSnapshot{}, err
	}
	snap := parseSysctlKstats(res.Stdout)
	if len(snap.Misc["arcstats"]) == 0 {
		return snap, errors.New("sysctl returned no ARC statistics")
	}
	return snap, nil
}

// Kstats implements Platform.
func (p *FreeBSDPlatform) Kstats(ctx context.Context) (KstatSnapshot, error) {
	res, err := p.Run.Run(ctx, p.Paths.Sysctl, "-q", "kstat.zfs")
	if err != nil {
		return KstatSnapshot{}, err
	}
	snap := parseSysctlKstats(res.Stdout)
	delete(snap.Misc, "arcstats")
	return snap, nil
}

const (
	groupChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_"
	statChars  = groupChars + "-"
	hexChars   = "0123456789ABCDEFabcdef"
)

// only reports whether s is not empty and holds only bytes from chars.
func only(s, chars string) bool { return s != "" && strings.Trim(s, chars) == "" }

// cutStat splits "<statistic>: <value>".
func cutStat(s string) (stat, value string, ok bool) {
	stat, value, ok = strings.Cut(s, ": ")
	return stat, value, ok && only(stat, statChars)
}

// sysctlMisc splits "kstat.zfs.misc.<group>.<statistic>: <value>".
func sysctlMisc(line string) (group, stat, value string, ok bool) {
	rest, ok := strings.CutPrefix(line, "kstat.zfs.misc.")
	if ok {
		group, rest, ok = strings.Cut(rest, ".")
	}
	if !ok || !only(group, groupChars) {
		return "", "", "", false
	}
	stat, value, ok = cutStat(rest)
	return group, stat, value, ok
}

// cutPool splits "kstat.zfs.<pool><sep><tail>" at the last sep for which
// valid(tail) holds.
func cutPool(line, sep string, valid func(tail string) bool) (pool string, ok bool) {
	rest, ok := strings.CutPrefix(line, "kstat.zfs.")
	if !ok {
		return "", false
	}
	for end := len(rest); ; {
		i := strings.LastIndex(rest[:end], sep)
		if i <= 0 {
			return "", false
		}
		if valid(rest[i+len(sep):]) {
			return rest[:i], true
		}
		// The next search keeps all but the last byte of this separator,
		// because separators can overlap.
		end = i + len(sep) - 1
	}
}

// sysctlIOStats splits "kstat.zfs.<pool>.misc.iostats.<statistic>: <value>".
func sysctlIOStats(line string) (pool, stat, value string, ok bool) {
	pool, ok = cutPool(line, ".misc.iostats.", func(tail string) bool {
		stat, value, ok = cutStat(tail)
		return ok
	})
	if !ok {
		return "", "", "", false
	}
	return pool, stat, value, true
}

// sysctlObjset splits
// "kstat.zfs.<pool>.dataset.objset-0x<hex>.<statistic>: <value>".
func sysctlObjset(line string) (pool, objset, stat, value string, ok bool) {
	pool, ok = cutPool(line, ".dataset.", func(tail string) bool {
		var rest string
		objset, rest, ok = strings.Cut(tail, ".")
		hex, isObjset := strings.CutPrefix(objset, "objset-0x")
		if !ok || !isObjset || !only(hex, hexChars) {
			return false
		}
		stat, value, ok = cutStat(rest)
		return ok
	})
	if !ok {
		return "", "", "", "", false
	}
	return pool, objset, stat, value, true
}

type objsetKey struct{ pool, objset string }

// sysctlKstats gathers the statistics of sysctl(8) lines. It keeps the order
// in which pools and datasets first appear.
type sysctlKstats struct {
	misc     map[string]map[string]float64
	pools    map[string]*PoolKstats
	poolKeys []string
	objsets  map[objsetKey]*DatasetKstats
	objKeys  []objsetKey
}

func parseSysctlKstats(data []byte) KstatSnapshot {
	k := sysctlKstats{
		misc:    map[string]map[string]float64{},
		pools:   map[string]*PoolKstats{},
		objsets: map[objsetKey]*DatasetKstats{},
	}
	for line := range lines(data) {
		k.add(line)
	}
	return k.snapshot()
}

func (k *sysctlKstats) add(line string) {
	if group, stat, value, ok := sysctlMisc(line); ok {
		k.addMisc(group, stat, value)
	} else if pool, stat, value, ok := sysctlIOStats(line); ok {
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			k.pool(pool).IOStats[stat] = v
		}
	} else if pool, objset, stat, value, ok := sysctlObjset(line); ok {
		k.addObjset(objsetKey{pool, objset}, stat, value)
	}
}

func (k *sysctlKstats) addMisc(group, stat, value string) {
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return
	}
	if k.misc[group] == nil {
		k.misc[group] = map[string]float64{}
	}
	k.misc[group][stat] = v
}

func (k *sysctlKstats) addObjset(key objsetKey, stat, value string) {
	ds, ok := k.objsets[key]
	if !ok {
		ds = &DatasetKstats{Stats: map[string]float64{}}
		key.pool = k.pool(key.pool).Pool
		k.objsets[key] = ds
		k.objKeys = append(k.objKeys, key)
	}
	if stat == "dataset_name" {
		ds.Name = strings.Clone(value)
	} else if v, err := strconv.ParseFloat(value, 64); err == nil {
		ds.Stats[stat] = v
	}
}

func (k *sysctlKstats) pool(name string) *PoolKstats {
	if p, ok := k.pools[name]; ok {
		return p
	}
	name = strings.Clone(name)
	p := &PoolKstats{Pool: name, IOStats: map[string]float64{}}
	k.pools[name] = p
	k.poolKeys = append(k.poolKeys, name)
	return p
}

func (k *sysctlKstats) snapshot() KstatSnapshot {
	for _, key := range k.objKeys {
		if ds := k.objsets[key]; ds.Name != "" {
			p := k.pools[key.pool]
			p.Datasets = append(p.Datasets, *ds)
		}
	}
	snap := KstatSnapshot{Misc: k.misc}
	for _, name := range k.poolKeys {
		snap.Pools = append(snap.Pools, *k.pools[name])
	}
	return snap
}
