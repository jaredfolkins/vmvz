//go:build darwin

package vmvz_test

import (
	"context"
	"fmt"
	"time"

	"github.com/jaredfolkins/vmvz"
)

func ExampleVirtualMachine_StateChangedNotify() {
	loader, err := vmvz.NewLinuxBootLoader("testdata/Image", vmvz.WithInitrd("testdata/initramfs.cpio.gz"))
	if err != nil {
		fmt.Println(err)
		return
	}
	config, err := vmvz.NewVirtualMachineConfiguration(loader, 1, 512*1024*1024)
	if err != nil {
		fmt.Println(err)
		return
	}
	machine, err := vmvz.NewVirtualMachine(config)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer func() {
		if machine.CanStop() {
			if err := machine.Stop(); err != nil {
				fmt.Println(err)
			}
		}
	}()

	changed := make(chan vmvz.VirtualMachineState, 1)
	stop, err := machine.StateChangedNotify(changed)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer stop()
	if err := machine.Start(); err != nil {
		fmt.Println(err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Notifications can be dropped. Read the current state before each wait.
	for machine.State() != vmvz.VirtualMachineStateRunning {
		select {
		case <-changed:
		case <-ctx.Done():
			fmt.Println(ctx.Err())
			return
		}
	}
	fmt.Println("running")
	// Output: running
}

// A caller can close its channel after stopping every registration that uses it.
func ExampleVirtualMachine_StateChangedNotify_stop() {
	loader, err := vmvz.NewLinuxBootLoader("testdata/Image", vmvz.WithInitrd("testdata/initramfs.cpio.gz"))
	if err != nil {
		fmt.Println(err)
		return
	}
	config, err := vmvz.NewVirtualMachineConfiguration(loader, 1, 512*1024*1024)
	if err != nil {
		fmt.Println(err)
		return
	}
	machine, err := vmvz.NewVirtualMachine(config)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer func() {
		if machine.CanStop() {
			if err := machine.Stop(); err != nil {
				fmt.Println(err)
			}
		}
	}()

	changed := make(chan vmvz.VirtualMachineState, 1)
	stop, err := machine.StateChangedNotify(changed)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer stop()
	if err := machine.Start(); err != nil {
		fmt.Println(err)
		return
	}

	stop()
	close(changed)
	if err := machine.Stop(); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(machine.State() == vmvz.VirtualMachineStateStopped)
	// Output: true
}
