//go:build darwin && !arm64
// +build darwin,!arm64

package main

import "github.com/jaredfolkins/vmvz"

func createRosettaDirectoryShareConfiguration() (*vmvz.VirtioFileSystemDeviceConfiguration, error) {
	return nil, errIgnoreInstall
}
