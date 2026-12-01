//go:build !windows || !amd64

package radio

import "errors"

var errUnsupported = errors.ErrUnsupported

// State 在非 Windows/amd64 平台不可用。
func State(Kind) (enabled, present bool, err error) { return false, false, errUnsupported }

// SetEnabled 在非 Windows/amd64 平台不可用。
func SetEnabled(Kind, bool) error { return errUnsupported }
