package vmvz_test

import (
	"path/filepath"
	"testing"

	"github.com/jaredfolkins/vmvz"
)

func TestVirtualMachineConfigurationCPUCount(t *testing.T) {
	if vmvz.Available(12) {
		t.Skip("requires macOS 12")
	}
	store, err := vmvz.NewEFIVariableStore(filepath.Join(t.TempDir(), "efi"), vmvz.WithCreatingEFIVariableStore())
	if err != nil {
		t.Fatal(err)
	}
	boot, err := vmvz.NewEFIBootLoader(vmvz.WithEFIVariableStore(store))
	if err != nil {
		t.Fatal(err)
	}
	minimumCPUCount := vmvz.VirtualMachineConfigurationMinimumAllowedCPUCount()
	for _, tc := range []struct {
		name  string
		cpu   uint
		valid bool
	}{
		{
			name:  "minimum",
			cpu:   minimumCPUCount,
			valid: true,
		},
		{
			name:  "exceeds 32 bits",
			cpu:   1<<32 + minimumCPUCount,
			valid: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, err := vmvz.NewVirtualMachineConfiguration(boot, tc.cpu, vmvz.VirtualMachineConfigurationMinimumAllowedMemorySize())
			if err != nil {
				t.Fatal(err)
			}
			valid, err := config.Validate()
			if valid != tc.valid || (err == nil) != tc.valid {
				t.Fatalf("CPU count %d: Validate() = %t, %v; want valid = %t", tc.cpu, valid, err, tc.valid)
			}
		})
	}
}
