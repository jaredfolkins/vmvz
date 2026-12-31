//go:build darwin

package vmvz_test

import (
	"errors"
	"testing"

	"github.com/jaredfolkins/vmvz"
)

func TestGenericPlatformConfigurationNestedVirtualizationEnabled(t *testing.T) {
	if vmvz.Available(12) {
		t.Skip("generic platform configuration requires macOS 12 or later")
	}
	configuration, err := vmvz.NewGenericPlatformConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	enabled, err := configuration.IsNestedVirtualizationEnabled()
	if vmvz.Available(15) {
		if enabled || (!errors.Is(err, vmvz.ErrUnsupportedOSVersion) && !errors.Is(err, vmvz.ErrBuildTargetOSVersion)) {
			t.Fatalf("got (%v, %v), want false and an unsupported-version error", enabled, err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Fatal("nested virtualization is enabled by default")
	}

	if vmvz.IsNestedVirtualizationSupported() {
		if err := configuration.SetNestedVirtualizationEnabled(true); err != nil {
			t.Fatal(err)
		}
		enabled, err = configuration.IsNestedVirtualizationEnabled()
		if err != nil {
			t.Fatal(err)
		}
		if !enabled {
			t.Fatal("nested virtualization is disabled after enabling it")
		}
	}
	if err := configuration.SetNestedVirtualizationEnabled(false); err != nil {
		t.Fatal(err)
	}
	enabled, err = configuration.IsNestedVirtualizationEnabled()
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Fatal("nested virtualization is enabled after disabling it")
	}
}
