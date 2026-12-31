//go:build darwin && arm64
// +build darwin,arm64

package main

import (
	"fmt"
	"log"

	"github.com/jaredfolkins/vmvz"
	"github.com/Songmu/prompter"
)

func createRosettaDirectoryShareConfiguration() (*vmvz.VirtioFileSystemDeviceConfiguration, error) {
	config, err := vmvz.NewVirtioFileSystemDeviceConfiguration("vz-rosetta")
	if err != nil {
		return nil, fmt.Errorf("failed to create a new virtio file system configuration: %w", err)
	}
	availability := vmvz.LinuxRosettaDirectoryShareAvailability()
	switch availability {
	case vmvz.LinuxRosettaAvailabilityNotSupported:
		return nil, fmt.Errorf("not supported rosetta: %w", errIgnoreInstall)
	case vmvz.LinuxRosettaAvailabilityNotInstalled:
		want := prompter.YN("Do you want to install rosetta?", false)
		if !want {
			return nil, errIgnoreInstall
		}
		log.Println("installing rosetta...")
		if err := vmvz.LinuxRosettaDirectoryShareInstallRosetta(); err != nil {
			return nil, fmt.Errorf("failed to install rosetta: %w", err)
		}
		log.Println("complete.")
	case vmvz.LinuxRosettaAvailabilityInstalled:
		// nothing to do
	}

	rosettaShare, err := vmvz.NewLinuxRosettaDirectoryShare()
	if err != nil {
		return nil, fmt.Errorf("failed to create a new rosetta directory share: %w", err)
	}
	config.SetDirectoryShare(rosettaShare)

	return config, nil
}
