//go:build freebsd

package process

import "golang.org/x/sys/unix"

func sysctlRaw(name string, args ...int) ([]byte, error) {
	return unix.SysctlRaw(name, args...) //nolint:wrapcheck // The caller adds the sysctl's name.
}
