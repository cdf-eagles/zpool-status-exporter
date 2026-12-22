//go:build !freebsd

package process

import "errors"

func sysctlRaw(string, ...int) ([]byte, error) { return nil, errors.ErrUnsupported }
