# vmvz — Go Bindings for Apple [Virtualization.framework](https://developer.apple.com/documentation/virtualization?language=objc)

[![Build](https://github.com/jaredfolkins/vmvz/actions/workflows/compile.yml/badge.svg)](https://github.com/jaredfolkins/vmvz/actions/workflows/compile.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/jaredfolkins/vmvz.svg)](https://pkg.go.dev/github.com/jaredfolkins/vmvz)

`vmvz` provides Go bindings for Apple's `Virtualization.framework` on Apple Silicon and Intel Macs, including macOS 26/27 virtualization APIs, headless VNC server support (`VNCServer`), `vmnet`/`vmnetsock` virtual networking, `diskimagekit` layered RAW/ASIF disk stacks, custom Virtio devices, and embeddable guest display views.

Originally forked from [Code-Hex/vz](https://github.com/Code-Hex/vz) (`v4.0.0`, MIT License) and maintained independently as `github.com/jaredfolkins/vmvz`.

## Requirements

- Go 1.26.0 or later.
- macOS 12 Monterey or later with Go 1.26.x (individual framework APIs may require newer macOS releases).
- Xcode or Command Line Tools with `CGO_ENABLED=1`.

A normal `go build` compiles the Objective-C helpers and links Apple's frameworks. Most framework calls use generated `purego` bindings.

## Installation

```sh
go get github.com/jaredfolkins/vmvz
```

## Feature Overview

- Virtualize Linux (`x86_64`, `arm64`) and macOS (`arm64`) with save/restore, Rosetta, EFI Secure Boot, and macOS 27 guest provisioning.
- First-class headless VNC server (`vmvz.StartVNCServer`) with password or explicit unauthenticated mode and live display resizing (`GraphicsDisplay.ReconfigureWithSizeInPixels`).
- Live VM device reconfiguration (directory shares, network/console attachments, displays).
- `vmnet` and `vmnetsock` packages for batched packet I/O, port forwarding, and Virtio TCP/UDP offloads.
- `diskimagekit` package for RAW/ASIF layered disk stacks and local NBD `DiskImageServer`.
- Native USB passthrough (`VZUSBPassthroughDevice`) and custom Go Virtio devices (`VZCustomVirtioDevice`).
- Embeddable native GUI `VirtualMachineView` (examples in [example/](example)).

## Headless VNC Example

```go
srv, err := vmvz.StartVNCServer(vm, vmvz.WithVNCPassword("ephemeral-secret"))
if err != nil {
	return err
}
defer srv.Stop()
fmt.Printf("VNC listening on 127.0.0.1:%d\n", srv.Port())
```

## Entitlements

Binaries using `Virtualization.framework` must be signed with `com.apple.security.virtualization`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>com.apple.security.virtualization</key>
	<true/>
</dict>
</plist>
```

```sh
codesign --entitlements vz.entitlements -s - <YOUR BINARY PATH>
```

## License

MIT License — see [LICENSE](LICENSE). Based on `github.com/Code-Hex/vz` by codehex.
