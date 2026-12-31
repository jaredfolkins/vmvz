//go:build darwin && arm64

package vmvz

func wrapLinuxRosettaDirectoryShare(ptr *pointer) DirectoryShare {
	return &LinuxRosettaDirectoryShare{
		pointer: ptr,
	}
}
