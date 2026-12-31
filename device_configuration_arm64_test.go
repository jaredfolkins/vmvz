//go:build darwin && arm64

package vmvz_test

import (
	"runtime"
	"testing"

	"github.com/jaredfolkins/vmvz"
	"github.com/jaredfolkins/vmvz/internal/objc"
	"github.com/jaredfolkins/vmvz/internal/vzbridge"
	pureobjc "github.com/ebitengine/purego/objc"
)

func TestMacInputConfigurations(t *testing.T) {
	t.Run("keyboard", func(t *testing.T) {
		checkNativeClass(t, 14, vmvz.NewMacKeyboardConfiguration, "VZMacKeyboardConfiguration")
	})
	t.Run("trackpad", func(t *testing.T) {
		checkNativeClass(t, 13, vmvz.NewMacTrackpadConfiguration, "VZMacTrackpadConfiguration")
	})
}

func TestMacGraphicsConfigurationDisplays(t *testing.T) {
	if vmvz.Available(12) {
		t.Skip("requires macOS 12")
	}
	device, err := vmvz.NewMacGraphicsDeviceConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.KeepAlive(device)
	display, err := vmvz.NewMacGraphicsDisplayConfiguration(1920, 1080, 144)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int64{"widthInPixels": 1920, "heightInPixels": 1080, "pixelsPerInch": 144} {
		if got := nativeProperty[int64](display, name); got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
	device.SetDisplays(display)
	objc.Release(display)
	array := vzbridge.VZMacGraphicsDeviceConfiguration_Displays(device)
	if count := vzbridge.NSArray_Count(array); count != 1 {
		t.Fatalf("display count = %d, want 1", count)
	}
	item := vzbridge.NSArray_ObjectAtIndex(array, 0)
	if nativeProperty[int64](item, "pixelsPerInch") != 144 {
		t.Fatal("display was not retained by the graphics configuration")
	}
	objc.Release(item)
	objc.Release(array)
	device.SetDisplays()
	if count := nativeProperty[pureobjc.ID](device, "displays").Send(pureobjc.RegisterName("count")); count != 0 {
		t.Fatalf("cleared displays count = %d", count)
	}
}
