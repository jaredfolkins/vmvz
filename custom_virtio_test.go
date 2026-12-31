package vmvz_test

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jaredfolkins/vmvz"
)

func TestCustomVirtioConfiguration(t *testing.T) {
	if vmvz.Available(27) {
		t.Skip("requires macOS 27")
	}
	data := []byte{1, 2, 3, 4}
	specific, err := vmvz.NewVirtioDeviceSpecificConfiguration(data)
	if err != nil {
		t.Fatal(err)
	}
	data[0] = 99
	if got := specific.ConfigurationData(); !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Fatalf("configuration data = %v", got)
	}
	region, err := vmvz.NewVirtioSharedMemoryRegionConfiguration(2, 65536)
	if err != nil {
		t.Fatal(err)
	}
	config, err := vmvz.NewCustomVirtioDeviceConfiguration(4, 0xff, 0, 1,
		vmvz.WithCustomVirtioMandatoryFeatures(vmvz.VirtioFeatureSet{
			Subset0: 1,
		}),
		vmvz.WithCustomVirtioOptionalFeatures(vmvz.VirtioFeatureSet{
			Subset0: 2,
		}),
		vmvz.WithCustomVirtioDeviceSpecificConfiguration(specific),
		vmvz.WithCustomVirtioSharedMemoryRegions(region),
	)
	if err != nil {
		t.Fatal(err)
	}
	if config.DeviceID() != 4 || config.PCIClassID() != 0xff || config.PCISubclassID() != 0 || config.VirtioQueueCount() != 1 {
		t.Fatal("device identifiers or queue count changed")
	}
	if config.MandatoryFeatures().Subset0 != 1 || config.OptionalFeatures().Subset0&2 != 2 {
		t.Fatalf("features mandatory=%#v optional=%#v", config.MandatoryFeatures(), config.OptionalFeatures())
	}
	if got := config.DeviceSpecificConfiguration().ConfigurationData(); !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Fatalf("device data = %v", got)
	}
	regions := config.SharedMemoryRegions()
	if len(regions) != 1 || regions[0].RegionID() != 2 || regions[0].Size() != 65536 {
		t.Fatalf("shared memory regions = %v", regions)
	}
}

type customVirtioTestDelegate struct {
	created  chan *vmvz.CustomVirtioDevice
	contexts chan vmvz.CustomVirtioContext
	unblock  <-chan struct{}
}

func (d *customVirtioTestDelegate) DidCreateDevice(ctx vmvz.CustomVirtioContext, device *vmvz.CustomVirtioDevice) {
	ctx.RunOnDeviceQueue(func() error {
		device.NegotiatedFeatures()
		device.QueueAtIndex(0)
		device.SharedMemoryRegions()
		return nil
	})
	if d.contexts != nil {
		d.contexts <- ctx
	}
	d.created <- device
	if d.unblock != nil {
		<-d.unblock
	}
}

func (*customVirtioTestDelegate) DidReceiveNotificationForQueue(vmvz.CustomVirtioContext, *vmvz.CustomVirtioDevice, *vmvz.VirtioQueue) {
}

func (*customVirtioTestDelegate) DidAcceptDriverOK(vmvz.CustomVirtioContext, *vmvz.CustomVirtioDevice) {}

func (*customVirtioTestDelegate) WillStop(vmvz.CustomVirtioContext, *vmvz.CustomVirtioDevice) {}

func (*customVirtioTestDelegate) WillPause(vmvz.CustomVirtioContext, *vmvz.CustomVirtioDevice) {}

func (*customVirtioTestDelegate) WillResume(vmvz.CustomVirtioContext, *vmvz.CustomVirtioDevice) {}

func (*customVirtioTestDelegate) WillReset(vmvz.CustomVirtioContext, *vmvz.CustomVirtioDevice) {}

func TestCustomVirtioProvider(t *testing.T) {
	if vmvz.Available(27) {
		t.Skip("requires macOS 27")
	}
	unblock := make(chan struct{})
	delegate := &customVirtioTestDelegate{
		created: make(chan *vmvz.CustomVirtioDevice, 1),
		unblock: unblock,
	}
	releaseCallback := sync.OnceFunc(func() { close(unblock) })
	provider, err := vmvz.NewCustomVirtioDeviceDelegateProvider(delegate)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	closeStarted := make(chan struct{})
	startClose := sync.OnceFunc(func() {
		go func() {
			close(closeStarted)
			provider.Close()
			provider.Close()
			close(closed)
		}()
	})
	t.Cleanup(func() {
		releaseCallback()
		startClose()
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Error("provider cleanup did not finish")
		}
	})
	config := customVirtioMachineConfiguration(t, provider)
	machineReady := make(chan *vmvz.VirtualMachine, 1)
	machineError := make(chan error, 1)
	go func() {
		machine, err := vmvz.NewVirtualMachine(config)
		if err != nil {
			machineError <- err
			return
		}
		machineReady <- machine
	}()
	select {
	case <-delegate.created:
	case err := <-machineError:
		releaseCallback()
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		releaseCallback()
		t.Fatal("device creation callback did not return")
	}
	startClose()
	<-closeStarted
	select {
	case <-closed:
		t.Fatal("Close returned while the delegate was blocked")
	case <-time.After(100 * time.Millisecond):
	}
	releaseCallback()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not finish after the callback returned")
	}

	var machine *vmvz.VirtualMachine
	select {
	case machine = <-machineReady:
	case err := <-machineError:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("virtual machine construction did not finish")
	}

	runtime.KeepAlive(machine)
}

func customVirtioMachineConfiguration(t *testing.T, provider *vmvz.CustomVirtioDeviceDelegateProvider) *vmvz.VirtualMachineConfiguration {
	t.Helper()
	specific, err := vmvz.NewVirtioDeviceSpecificConfiguration([]byte{0})
	if err != nil {
		t.Fatal(err)
	}
	custom, err := vmvz.NewCustomVirtioDeviceConfiguration(4, 0xff, 0, 1, vmvz.WithCustomVirtioProvider(provider), vmvz.WithCustomVirtioDeviceSpecificConfiguration(specific))
	if err != nil {
		t.Fatal(err)
	}
	store, err := vmvz.NewEFIVariableStore(t.TempDir()+"/efi", vmvz.WithCreatingEFIVariableStore())
	if err != nil {
		t.Fatal(err)
	}
	boot, err := vmvz.NewEFIBootLoader(vmvz.WithEFIVariableStore(store))
	if err != nil {
		t.Fatal(err)
	}
	config, err := vmvz.NewVirtualMachineConfiguration(boot, 1, 1024*1024*1024, vmvz.WithCustomVirtioDevices(custom))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Validate(); err != nil {
		t.Fatal(err)
	}
	return config
}

func TestCustomVirtioContext(t *testing.T) {
	if vmvz.Available(27) {
		t.Skip("requires macOS 27")
	}
	type contextKey struct{}
	parent, cancel := context.WithTimeout(context.WithValue(context.Background(), contextKey{}, "parent"), time.Minute)
	defer cancel()
	for _, withParent := range []bool{false, true} {
		name := "background"
		var options []vmvz.CustomVirtioDeviceDelegateProviderOption
		if withParent {
			name = "parent"
			options = append(options, vmvz.WithCustomVirtioContext(parent))
		}
		t.Run(name, func(t *testing.T) {
			delegate := &customVirtioTestDelegate{
				created:  make(chan *vmvz.CustomVirtioDevice, 1),
				contexts: make(chan vmvz.CustomVirtioContext, 1),
			}
			provider, err := vmvz.NewCustomVirtioDeviceDelegateProvider(delegate, options...)
			if err != nil {
				t.Fatal(err)
			}
			defer provider.Close()
			machine, err := vmvz.NewVirtualMachine(customVirtioMachineConfiguration(t, provider))
			if err != nil {
				t.Fatal(err)
			}
			defer runtime.KeepAlive(machine)
			ctx := <-delegate.contexts
			device := <-delegate.created
			if withParent {
				deadline, ok := ctx.Deadline()
				want, _ := parent.Deadline()
				if !ok || !deadline.Equal(want) || ctx.Done() != parent.Done() || ctx.Value(contextKey{}) != "parent" {
					t.Fatal("delegate context does not forward its parent")
				}
				cancel()
				if ctx.Err() != context.Canceled {
					t.Fatalf("Err = %v, want context.Canceled", ctx.Err())
				}
			} else if _, ok := ctx.Deadline(); ok || ctx.Done() != nil || ctx.Err() != nil {
				t.Fatal("default context is not a background context")
			}
			if !withParent {
				return
			}
			wantErr := errors.New("queue operation")
			if err := ctx.RunOnDeviceQueue(func() error {
				device.NegotiatedFeatures()
				return ctx.RunOnDeviceQueue(func() error { return wantErr })
			}); err != wantErr {
				t.Fatalf("nested queue operation = %v, want original error", err)
			}
			func() {
				defer func() {
					if got := recover(); got != wantErr {
						t.Errorf("recovered panic = %v, want original error", got)
					}
				}()
				ctx.RunOnDeviceQueue(func() error { panic(wantErr) })
			}()
			updated, err := vmvz.NewVirtioDeviceSpecificConfiguration([]byte{1})
			if err != nil {
				t.Fatal(err)
			}
			completed := make(chan error, 1)
			if err := ctx.RunOnDeviceQueue(func() error {
				return device.UpdateDeviceSpecificConfiguration(updated, func(err error) {
					completed <- err
				})
			}); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-completed:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("configuration update did not complete after RunOnDeviceQueue returned")
			}
			var count int
			var workers sync.WaitGroup
			for i := 0; i < 4; i++ {
				workers.Add(1)
				go func() {
					defer workers.Done()
					for j := 0; j < 20; j++ {
						ctx.RunOnDeviceQueue(func() error {
							count++
							return nil
						})
					}
				}()
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				provider.Close()
			}()
			workers.Wait()
			if count != 80 {
				t.Fatalf("serialized updates = %d, want 80", count)
			}
		})
	}
	if provider, err := vmvz.NewCustomVirtioDeviceDelegateProvider(&customVirtioTestDelegate{}, vmvz.WithCustomVirtioContext(nil)); err == nil {
		provider.Close()
		t.Fatal("nil parent context was accepted")
	}
}
