package vmvz_test

import (
	"testing"

	"github.com/jaredfolkins/vmvz"
)

func TestConfigurationRejectsNilDevices(t *testing.T) {
	if vmvz.Available(27) {
		t.Skip("requires macOS 27")
	}
	boot, err := vmvz.NewEFIBootLoader()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		create func() error
	}{
		{
			"custom device",
			func() error {
				_, err := vmvz.NewVirtualMachineConfiguration(boot, 1, 1024*1024*1024, vmvz.WithCustomVirtioDevices(nil))
				return err
			},
		},
		{
			"zero custom device",
			func() error {
				_, err := vmvz.NewVirtualMachineConfiguration(boot, 1, 1024*1024*1024, vmvz.WithCustomVirtioDevices(&vmvz.CustomVirtioDeviceConfiguration{}))
				return err
			},
		},
		{
			"memory region",
			func() error {
				_, err := vmvz.NewCustomVirtioDeviceConfiguration(4, 0xff, 0, 1, vmvz.WithCustomVirtioSharedMemoryRegions(nil))
				return err
			},
		},
		{
			"zero memory region",
			func() error {
				_, err := vmvz.NewCustomVirtioDeviceConfiguration(4, 0xff, 0, 1, vmvz.WithCustomVirtioSharedMemoryRegions(&vmvz.VirtioSharedMemoryRegionConfiguration{}))
				return err
			},
		},
		{
			"USB mass storage",
			func() error {
				_, err := vmvz.NewXHCIControllerConfiguration(vmvz.WithUSBDevices((*vmvz.USBMassStorageDeviceConfiguration)(nil)))
				return err
			},
		},
		{
			"USB passthrough",
			func() error {
				_, err := vmvz.NewXHCIControllerConfiguration(vmvz.WithUSBDevices((*vmvz.USBPassthroughDeviceConfiguration)(nil)))
				return err
			},
		},
		{
			"zero USB mass storage",
			func() error {
				_, err := vmvz.NewXHCIControllerConfiguration(vmvz.WithUSBDevices(&vmvz.USBMassStorageDeviceConfiguration{}))
				return err
			},
		},
		{
			"zero USB passthrough",
			func() error {
				_, err := vmvz.NewXHCIControllerConfiguration(vmvz.WithUSBDevices(&vmvz.USBPassthroughDeviceConfiguration{}))
				return err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.create(); err == nil {
				t.Fatal("invalid configuration succeeded")
			}
		})
	}
}
