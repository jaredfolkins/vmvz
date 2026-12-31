package vmnet

import (
	"github.com/jaredfolkins/vmvz/internal/macos"
	"github.com/jaredfolkins/vmvz/internal/vzbridge"
)

func Available(version float64) bool {
	return macos.Available(version, vzbridge.SDKVersion) != nil
}
