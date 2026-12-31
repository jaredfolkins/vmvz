package vmvz_test

import (
	"os"
	"testing"
	"time"

	"github.com/jaredfolkins/vmvz"
	"golang.org/x/sys/unix"
)

func TestRuntimeNetworkConnection(t *testing.T) {
	if vmvz.Available(12) {
		t.Skip("requires macOS 12")
	}
	var clientAttachments, peerAttachments []vmvz.NetworkDeviceAttachment
	for range 2 {
		fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
		if err != nil {
			t.Fatal(err)
		}
		files := []*os.File{os.NewFile(uintptr(fds[0]), "client"), os.NewFile(uintptr(fds[1]), "peer")}
		for _, f := range files {
			t.Cleanup(func() { f.Close() })
		}
		client, err := vmvz.NewFileHandleNetworkDeviceAttachment(files[0])
		if err != nil {
			t.Fatal(err)
		}
		peer, err := vmvz.NewFileHandleNetworkDeviceAttachment(files[1])
		if err != nil {
			t.Fatal(err)
		}
		clientAttachments = append(clientAttachments, client)
		peerAttachments = append(peerAttachments, peer)
	}
	start := func(attachments ...vmvz.NetworkDeviceAttachment) *Container {
		t.Helper()
		vm := newVirtualizationMachine(t, func(config *vmvz.VirtualMachineConfiguration) error {
			nat, err := vmvz.NewNATNetworkDeviceAttachment()
			if err != nil {
				return err
			}
			attachments = append([]vmvz.NetworkDeviceAttachment{nat}, attachments...)
			var devices []*vmvz.VirtioNetworkDeviceConfiguration
			for _, attachment := range attachments {
				device, err := vmvz.NewVirtioNetworkDeviceConfiguration(attachment)
				if err != nil {
					return err
				}
				mac, err := vmvz.NewRandomLocallyAdministeredMACAddress()
				if err != nil {
					return err
				}
				device.SetMACAddress(mac)
				devices = append(devices, device)
			}
			config.SetNetworkDevicesVirtualMachineConfiguration(devices)
			return nil
		})
		t.Cleanup(func() {
			if err := vm.Shutdown(); err != nil {
				t.Error(err)
			}
		})
		return vm
	}
	run := func(vm *Container, command string) {
		t.Helper()
		if err := vm.conn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
			t.Fatal(err)
		}
		defer vm.conn.SetDeadline(time.Time{})
		session := vm.NewSession(t)
		defer session.Close()
		output, err := session.CombinedOutput(command)
		if err != nil {
			t.Fatalf("%s: %v\n%s", command, err, output)
		}
	}
	peer := start(peerAttachments...)
	run(peer, "ip addr add 192.0.2.2/24 dev eth1 && ip link set eth1 up && ip addr add 198.51.100.2/24 dev eth2 && ip link set eth2 up")
	client := start(clientAttachments[0])
	run(client, "ip addr add 192.0.2.1/24 dev eth1 && ip link set eth1 up")
	run(client, "ping 192.0.2.2")
	devices := client.NetworkDevices()
	if len(devices) != 2 {
		t.Fatalf("got %d network devices, want 2", len(devices))
	}
	device := devices[1]
	if err := device.SetAttachment(clientAttachments[1]); err != nil {
		t.Fatal(err)
	}
	run(client, "ip addr del 192.0.2.1/24 dev eth1 && ip addr add 198.51.100.1/24 dev eth1")
	run(client, "ping 198.51.100.2")
	if err := device.SetAttachment(nil); err != nil {
		t.Fatal(err)
	}
	run(client, "if ping 198.51.100.2; then exit 1; fi")
	if err := device.SetAttachment(clientAttachments[1]); err != nil {
		t.Fatal(err)
	}
	run(client, "ping 198.51.100.2")
}
