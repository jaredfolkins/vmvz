package vmvz_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jaredfolkins/vmvz"
)

func TestRunningGraphicsDisplay(t *testing.T) {
	if vmvz.Available(14) {
		t.Skip("requires macOS 14")
	}
	vm := newVirtualizationMachine(t, func(config *vmvz.VirtualMachineConfiguration) error {
		graphics, err := vmvz.NewVirtioGraphicsDeviceConfiguration()
		if err != nil {
			return err
		}
		scanout, err := vmvz.NewVirtioGraphicsScanoutConfiguration(800, 600)
		if err != nil {
			return err
		}
		graphics.SetScanouts(scanout)
		config.SetGraphicsDevicesVirtualMachineConfiguration([]vmvz.GraphicsDeviceConfiguration{graphics})
		return nil
	})
	t.Cleanup(func() {
		if err := vm.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	displays := vm.GraphicsDevices()[0].Displays()
	if len(displays) != 1 {
		t.Fatalf("got %d displays, want 1", len(displays))
	}
	events := make(chan vmvz.GraphicsDisplayEvent, 16)
	stopGraphicsDisplayChanged, err := vm.GraphicsDisplayChangedNotify(events)
	if err != nil {
		t.Fatal(err)
	}
	defer stopGraphicsDisplayChanged()
	display := displays[0]
	if err := display.ReconfigureWithSizeInPixels(1024, 768); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for _, reconfiguring := range []bool{true, false} {
		select {
		case event := <-events:
			want := vmvz.GraphicsDisplayEvent{
				DeviceIndex:   0,
				DisplayIndex:  0,
				Reconfiguring: reconfiguring,
			}
			if event != want {
				t.Fatalf("display event = %+v, want %+v", event, want)
			}
		case <-timer.C:
			t.Fatal("missing display reconfiguration")
		}
	}

	if width, height := display.SizeInPixels(); width != 1024 || height != 768 {
		t.Fatalf("size = %gx%g, want 1024x768", width, height)
	}
	configuration, err := vmvz.NewVirtioGraphicsScanoutConfiguration(1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	if err := display.ReconfigureWithConfiguration(configuration); err != nil {
		t.Fatal(err)
	}
	if width, height := display.SizeInPixels(); width != 1280 || height != 720 {
		t.Fatalf("size = %gx%g, want 1280x720", width, height)
	}
	err = display.ReconfigureWithSizeInPixels(-1, 0)
	var nativeError *vmvz.NSError
	if !errors.As(err, &nativeError) {
		t.Fatalf("invalid size error = %v, want NSError", err)
	}
	if err := vm.conn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	defer vm.conn.SetDeadline(time.Time{})
	session := vm.NewSession(t)
	defer session.Close()
	if output, err := session.CombinedOutput("echo display-alive"); err != nil || string(output) != "display-alive\n" {
		t.Fatalf("guest response = %q, error = %v", output, err)
	}
}
