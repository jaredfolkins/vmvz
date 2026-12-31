package vmvz_test

import (
	"errors"

	"github.com/jaredfolkins/vmvz"
)

func ExampleErrUnsupportedOSVersion() {
	// The vmvz.NewSharedDirectory API is only available on macOS 11 or newer
	_, err := vmvz.NewSharedDirectory("/example/path", false)
	if errors.Is(err, vmvz.ErrUnsupportedOSVersion) {
		// When running on macOS 10, an error will be returned when
		// trying to use NewSharedDirectory().
	}
	// When running on macOS 11 or newer, vmvz.NewSharedDirectory() can be
	// called without getting an ErrUnsupportedOSVersion error.
}
