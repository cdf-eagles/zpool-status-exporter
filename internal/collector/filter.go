package collector

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// datasetFilter reports whether a dataset is exported; nil exports every one.
type datasetFilter func(name string) bool

func (f datasetFilter) keeps(name string) bool { return f == nil || f(name) }

// newDatasetFilter builds a filter from two regular expressions that match a
// whole dataset name. An empty include keeps every dataset, an empty exclude
// drops none, and exclude wins over include.
func newDatasetFilter(include, exclude string) (datasetFilter, error) {
	if include == "" && exclude == "" {
		return nil, nil
	}
	in, err := compileWhole("include", include)
	if err != nil {
		return nil, err
	}
	out, err := compileWhole("exclude", exclude)
	if err != nil {
		return nil, err
	}
	return func(name string) bool {
		return (in == nil || in.MatchString(name)) && (out == nil || !out.MatchString(name))
	}, nil
}

// compileWhole compiles expr to match a whole string; an empty expr is nil.
func compileWhole(which, expr string) (*regexp.Regexp, error) {
	if expr == "" {
		return nil, nil
	}
	// Compiled alone first, so that a stray parenthesis cannot close the
	// group and a message quotes the expression as given.
	re, err := regexp.Compile(expr)
	if err == nil {
		re, err = regexp.Compile(`^(?:` + expr + `)$`)
	}
	if err != nil {
		return nil, fmt.Errorf("collector: dataset %s expression: %w", which, err)
	}
	return re, nil
}

// KstatGroups returns the names of the kernel statistic groups that the kstat
// collector can export: the part of the metric name after zfs_.
func KstatGroups() []string {
	names := make([]string, 0, len(kstatMiscGroups))
	for _, g := range kstatMiscGroups {
		names = append(names, kstatGroupNames[g])
	}
	return names
}

// parseKstatGroups turns a comma-separated list of the names KstatGroups
// returns into kstat group names, in the order of kstatMiscGroups.
func parseKstatGroups(list string) ([]string, error) {
	known := KstatGroups()
	chosen := map[string]bool{}
	for name := range strings.SplitSeq(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if !slices.Contains(known, name) {
			return nil, fmt.Errorf("collector: unknown kstat group %q; known groups: %s", name, strings.Join(known, ", "))
		}
		chosen[name] = true
	}
	var groups []string
	for _, g := range kstatMiscGroups {
		if chosen[kstatGroupNames[g]] {
			groups = append(groups, g)
		}
	}
	return groups, nil
}
