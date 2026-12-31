package vmvz_test

import (
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/jaredfolkins/vmvz"
	"github.com/jaredfolkins/vmvz/internal/testhelper"
	"golang.org/x/crypto/ssh"
)

func setupConsoleConfig(config *vmvz.VirtualMachineConfiguration) error {
	serialPortAttachment, err := vmvz.NewFileHandleSerialPortAttachment(os.Stdin, os.Stderr)
	if err != nil {
		return fmt.Errorf("failed to create file handle serial port attachment: %w", err)
	}
	consoleConfig, err := vmvz.NewVirtioConsoleDeviceSerialPortConfiguration(serialPortAttachment)
	if err != nil {
		return fmt.Errorf("failed to create a console device serial port config: %w", err)
	}
	config.SetSerialPortsVirtualMachineConfiguration([]*vmvz.VirtioConsoleDeviceSerialPortConfiguration{
		consoleConfig,
	})
	return nil
}

func setupNetworkConfig(config *vmvz.VirtualMachineConfiguration) error {
	natAttachment, err := vmvz.NewNATNetworkDeviceAttachment()
	if err != nil {
		return fmt.Errorf("failed to create NAT network device attachment: %w", err)
	}
	networkConfig, err := vmvz.NewVirtioNetworkDeviceConfiguration(natAttachment)
	if err != nil {
		return fmt.Errorf("failed to create a network device config: %w", err)
	}
	config.SetNetworkDevicesVirtualMachineConfiguration([]*vmvz.VirtioNetworkDeviceConfiguration{
		networkConfig,
	})
	mac, err := vmvz.NewRandomLocallyAdministeredMACAddress()
	if err != nil {
		return fmt.Errorf("failed to generate random MAC address: %w", err)
	}
	networkConfig.SetMACAddress(mac)
	return nil
}

func setupConfiguration(bootLoader vmvz.BootLoader) (*vmvz.VirtualMachineConfiguration, error) {
	config, err := vmvz.NewVirtualMachineConfiguration(
		bootLoader,
		1,
		256*1024*1024,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create a new virtual machine config: %w", err)
	}

	// entropy device
	entropyConfig, err := vmvz.NewVirtioEntropyDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create entropy device config: %w", err)
	}
	config.SetEntropyDevicesVirtualMachineConfiguration([]*vmvz.VirtioEntropyDeviceConfiguration{
		entropyConfig,
	})

	// memory balloon device
	memoryBalloonDevice, err := vmvz.NewVirtioTraditionalMemoryBalloonDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create memory balloon device config: %w", err)
	}
	config.SetMemoryBalloonDevicesVirtualMachineConfiguration([]vmvz.MemoryBalloonDeviceConfiguration{
		memoryBalloonDevice,
	})

	// vsock device
	vsockDevice, err := vmvz.NewVirtioSocketDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create virtio socket device config: %w", err)
	}
	config.SetSocketDevicesVirtualMachineConfiguration([]vmvz.SocketDeviceConfiguration{
		vsockDevice,
	})

	if err := setupNetworkConfig(config); err != nil {
		return nil, err
	}

	return config, nil
}

type Container struct {
	*vmvz.VirtualMachine
	*ssh.Client
	conn net.Conn
}

func (c *Container) NewSession(t *testing.T) *ssh.Session {
	sshSession, err := c.Client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	testhelper.SetKeepAlive(t, sshSession)
	return sshSession
}

func (c *Container) Shutdown() error {
	defer func() {
		log.Println("shutdown done")
		c.Client.Close()
	}()

	vm := c.VirtualMachine

	if got := vm.State(); vmvz.VirtualMachineStateStopped == got {
		return nil
	}

	switch {
	case vm.CanStop():
		if err := vm.Stop(); err != nil {
			return fmt.Errorf("failed to call stop: %w", err)
		}
	case vm.CanRequestStop():
		if _, err := vm.RequestStop(); err != nil {
			return fmt.Errorf("failed to send request stop: %w", err)
		}
	default:
		sshSession, err := c.Client.NewSession()
		if err != nil {
			return fmt.Errorf("failed to create a new session: %w", err)
		}
		if err := sshSession.Run("poweroff"); err != nil {
			return fmt.Errorf("failed to run poweroff command: %w", err)
		}
	}

	return waitUntilState(3*time.Second, vm, vmvz.VirtualMachineStateStopped)
}

func getFreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func newVirtualizationMachine(
	t *testing.T,
	configs ...func(*vmvz.VirtualMachineConfiguration) error,
) *Container {
	port, err := getFreePort()
	if err != nil {
		t.Fatalf("failed to resolve free tcp addr: %v", err)
	}

	vmlinuz := "./testdata/Image"
	initramfs := "./testdata/initramfs.cpio.gz"
	cmdline := fmt.Sprintf("console=hvc0 vsock_port=%d", port)
	bootLoader, err := vmvz.NewLinuxBootLoader(
		vmlinuz,
		vmvz.WithCommandLine(cmdline),
		vmvz.WithInitrd(initramfs),
	)
	if err != nil {
		t.Fatal(err)
	}

	config, err := setupConfiguration(bootLoader)
	if err != nil {
		t.Fatal(err)
	}
	for _, setConfig := range configs {
		if err := setConfig(config); err != nil {
			t.Fatal(err)
		}
	}

	validated, err := config.Validate()
	if !validated || err != nil {
		t.Fatal(validated, err)
	}

	vm, err := vmvz.NewVirtualMachine(config)
	if err != nil {
		t.Fatal(err)
	}
	socketDevices := vm.SocketDevices()
	if len(socketDevices) != 1 {
		t.Fatalf("want the number of socket devices is 1 but got %d", len(socketDevices))
	}
	socketDevice := socketDevices[0]

	if canStart := vm.CanStart(); !canStart {
		t.Fatal("want CanStart is true")
	}

	if err := vm.Start(); err != nil {
		t.Fatal(err)
	}

	// Starting -> Running
	if err := waitUntilState(5*time.Second, vm, vmvz.VirtualMachineStateRunning); err != nil {
		t.Fatal(err)
	}

	sshConfig := testhelper.NewSshConfig("root", "passwd")

	// Workaround for macOS 11
	//
	// This is a workaround. This version of the API does not immediately return an error and
	// does not seem to have a connection timeout set.
	if vmvz.Available(12) {
		time.Sleep(5 * time.Second)
	} else {
		// Not immediately available in the x86_64 environment
		// so wait a little longer for the orbit before testing.
		time.Sleep(3 * time.Second)
	}

	const max = 5
	for i := 1; ; i++ {
		conn, err := socketDevice.Connect(uint32(port))
		if err != nil {
			var nserr *vmvz.NSError
			if !errors.As(err, &nserr) || i >= max {
				t.Fatal(err)
			}
			if nserr.Code == int(syscall.ECONNRESET) {
				t.Logf("retry vsock connect: %d", i)
				time.Sleep(backOffDelay(i))
				continue
			}
			t.Fatalf("failed to connect vsock: %v", err)
		}

		log.Println("setup ssh client in container")

		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			conn.Close()
			t.Fatal(err)
		}

		sshClient, err := testhelper.NewSshClient(conn, ":22", sshConfig)
		if err != nil {
			conn.Close()
			if errors.Is(err, os.ErrDeadlineExceeded) && i < max {
				t.Logf("retry SSH handshake: %d", i)
				continue
			}
			t.Fatalf("failed to create a new ssh client: %v", err)
		}

		t.Cleanup(func() {
			sshClient.Close()
		})
		if err := conn.SetDeadline(time.Time{}); err != nil {
			t.Fatal(err)
		}

		log.Println("container setup done")

		return &Container{
			VirtualMachine: vm,
			Client:         sshClient,
			conn:           conn,
		}
	}
}

func backOffDelay(retryAttempts int) time.Duration {
	factor := 0.5
	delay := math.Exp2(float64(retryAttempts)) * factor
	return time.Duration(math.Min(delay, 10)) * time.Second
}

func waitState(t *testing.T, wait time.Duration, vm *vmvz.VirtualMachine, want vmvz.VirtualMachineState) {
	t.Helper()
	if err := waitUntilState(wait, vm, want); err != nil {
		t.Fatal(err)
	}
}

var ErrErrorState = fmt.Errorf("error state")

func waitUntilState(wait time.Duration, vm *vmvz.VirtualMachine, want vmvz.VirtualMachineState) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	changed := make(chan vmvz.VirtualMachineState, 1)
	stopStateChanged, err := vm.StateChangedNotify(changed)
	if err != nil {
		return err
	}
	defer stopStateChanged()
	for {
		got := vm.State()
		if got == want {
			return nil
		}
		if got == vmvz.VirtualMachineStateError {
			return ErrErrorState
		}
		select {
		case <-changed:
		case <-timer.C:
			return fmt.Errorf("timedout waiting expected state: %s", want)
		}
	}
}

func TestRun(t *testing.T) {
	container := newVirtualizationMachine(t,
		func(vmc *vmvz.VirtualMachineConfiguration) error {
			return setupConsoleConfig(vmc)
		},
	)
	t.Cleanup(func() {
		if err := container.Shutdown(); err != nil {
			log.Println(err)
		}
	})

	sshSession := container.NewSession(t)
	defer sshSession.Close()

	vm := container.VirtualMachine

	if got := vm.State(); vmvz.VirtualMachineStateRunning != got {
		t.Fatalf("want state %v but got %v", vmvz.VirtualMachineStateRunning, got)
	}
	if got := vm.CanPause(); !got {
		t.Fatal("want CanPause is true")
	}
	changed := make(chan vmvz.VirtualMachineState, 8)
	stopStateChanged, err := vm.StateChangedNotify(changed)
	if err != nil {
		t.Fatal(err)
	}
	defer stopStateChanged()
	if err := vm.Pause(); err != nil {
		t.Fatal(err)
	}

	timeout := 5 * time.Second
	select {
	case <-changed:
	default:
		t.Fatal("pause did not notify state change")
	}
	waitState(t, timeout, vm, vmvz.VirtualMachineStatePaused)

	if got := vm.State(); vmvz.VirtualMachineStatePaused != got {
		t.Fatalf("want state %v but got %v", vmvz.VirtualMachineStatePaused, got)
	}
	if got := vm.CanResume(); !got {
		t.Fatal("want CanPause is true")
	}
	for len(changed) > 0 {
		<-changed
	}
	if err := vm.Resume(); err != nil {
		t.Fatal(err)
	}

	select {
	case <-changed:
	default:
		t.Fatal("resume did not notify state change")
	}
	waitState(t, timeout, vm, vmvz.VirtualMachineStateRunning)

	if got := vm.CanRequestStop(); !got {
		t.Fatal("want CanRequestStop is true")
	}
	if success, err := vm.RequestStop(); !success || err != nil {
		t.Error(success, err)
		return
	}

	waitState(t, 5*time.Second, vm, vmvz.VirtualMachineStateStopped)

	if got := vm.State(); vmvz.VirtualMachineStateStopped != got {
		t.Fatalf("want state %v but got %v", vmvz.VirtualMachineStateStopped, got)
	}
}

func TestStop(t *testing.T) {
	if vmvz.Available(12) {
		t.Skip("Stop is supported from macOS 12")
	}

	container := newVirtualizationMachine(t)
	t.Cleanup(func() {
		if err := container.Shutdown(); err != nil {
			log.Println(err)
		}
	})

	vm := container.VirtualMachine

	if got := vm.CanStop(); !got {
		t.Fatal("want CanRequestStop is true")
	}
	stops := make(chan struct{}, 1)
	stopGuestDidStop, err := vm.GuestDidStopNotify(stops)
	if err != nil {
		t.Fatal(err)
	}
	defer stopGuestDidStop()
	if err := vm.Stop(); err != nil {
		t.Fatal(err)
	}

	timeout := 3 * time.Second
	if err := waitUntilState(timeout, vm, vmvz.VirtualMachineStateStopped); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stops:
		t.Fatal("host Stop reported a guest shutdown")
	default:
	}
}

func TestVirtualMachineStateString(t *testing.T) {
	cases := []struct {
		state vmvz.VirtualMachineState
		want  string
	}{
		{
			state: vmvz.VirtualMachineStateStopped,
			want:  "VirtualMachineStateStopped",
		},
		{
			state: vmvz.VirtualMachineStateRunning,
			want:  "VirtualMachineStateRunning",
		},
		{
			state: vmvz.VirtualMachineStatePaused,
			want:  "VirtualMachineStatePaused",
		},
		{
			state: vmvz.VirtualMachineStateError,
			want:  "VirtualMachineStateError",
		},
		{
			state: vmvz.VirtualMachineStateStarting,
			want:  "VirtualMachineStateStarting",
		},
		{
			state: vmvz.VirtualMachineStatePausing,
			want:  "VirtualMachineStatePausing",
		},
		{
			state: vmvz.VirtualMachineStateResuming,
			want:  "VirtualMachineStateResuming",
		},
		{
			state: vmvz.VirtualMachineStateStopping,
			want:  "VirtualMachineStateStopping",
		},
		{
			state: vmvz.VirtualMachineStateSaving,
			want:  "VirtualMachineStateSaving",
		},
		{
			state: vmvz.VirtualMachineStateRestoring,
			want:  "VirtualMachineStateRestoring",
		},
	}
	for _, tc := range cases {
		got := tc.state.String()
		if tc.want != got {
			t.Fatalf("want %q but got %q", tc.want, got)
		}
	}
}

func TestRunIssue124(t *testing.T) {
	if os.Getenv("TEST_ISSUE_124") != "1" {
		t.Skip()
	}
	container := newVirtualizationMachine(t,
		func(vmc *vmvz.VirtualMachineConfiguration) error {
			return setupConsoleConfig(vmc)
		},
	)
	t.Cleanup(func() {
		if err := container.Shutdown(); err != nil {
			log.Println(err)
		}
	})

	sshSession := container.NewSession(t)
	defer sshSession.Close()

	vm := container.VirtualMachine

	if got := vm.State(); vmvz.VirtualMachineStateRunning != got {
		t.Fatalf("want state %v but got %v", vmvz.VirtualMachineStateRunning, got)
	}
	if got := vm.CanPause(); !got {
		t.Fatal("want CanPause is true")
	}
	if err := vm.Pause(); err != nil {
		t.Fatal(err)
	}

	timeout := 5 * time.Second
	if err := waitUntilState(timeout, vm, vmvz.VirtualMachineStatePaused); err != nil {
		t.Fatal(err)
	}

	if got := vm.State(); vmvz.VirtualMachineStatePaused != got {
		t.Fatalf("want state %v but got %v", vmvz.VirtualMachineStatePaused, got)
	}
	if got := vm.CanResume(); !got {
		t.Fatal("want CanPause is true")
	}
	if err := vm.Resume(); err != nil {
		t.Fatal(err)
	}

	if err := waitUntilState(timeout, vm, vmvz.VirtualMachineStateRunning); err != nil {
		t.Fatal(err)
	}

	if got := vm.CanRequestStop(); !got {
		t.Fatal("want CanRequestStop is true")
	}

	ch := make(chan bool)
	vm.SetMachineStateFinalizer(func() {
		ch <- true
	})

	runtime.GC()
	select {
	case <-ch:
		t.Errorf("expected finalizer do not run")
	case <-time.After(4 * time.Minute):
	}

	runtime.GC()
	sshSession.Run("poweroff")
	waitState(t, timeout, vm, vmvz.VirtualMachineStateStopped)

	if got := vm.State(); vmvz.VirtualMachineStateStopped != got {
		t.Fatalf("want state %v but got %v", vmvz.VirtualMachineStateStopped, got)
	}
}
