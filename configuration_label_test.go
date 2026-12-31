package vmvz_test

import (
	"strings"
	"testing"

	"github.com/jaredfolkins/vmvz"
)

func TestVirtualMachineLabel(t *testing.T) {
	if vmvz.Available(27) {
		t.Skip("requires macOS 27")
	}
	boot, err := vmvz.NewEFIBootLoader()
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"", " ", strings.Repeat("a", 65), "a\x00b", "\xff"} {
		if _, err := vmvz.NewVirtualMachineConfiguration(boot, 1, 1024*1024*1024, vmvz.WithVirtualMachineLabel(label)); err == nil {
			t.Fatalf("accepted label %q", label)
		}
	}
	for _, label := range []string{"Build VM", strings.Repeat("😀", 64)} {
		config, err := vmvz.NewVirtualMachineConfiguration(boot, 1, 1024*1024*1024, vmvz.WithVirtualMachineLabel(label))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := config.Label(); err != nil || got != label {
			t.Fatalf("label = %q, error = %v", got, err)
		}
	}
}
