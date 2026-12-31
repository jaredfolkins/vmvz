//go:build darwin

package vmvz_test

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jaredfolkins/vmvz"
)

func TestVNCServerValidation(t *testing.T) {
	if _, err := vmvz.StartVNCServer(nil, vmvz.WithVNCPassword("secret12")); err == nil {
		t.Fatal("expected error for nil VirtualMachine")
	}

	var dummy vmvz.VirtualMachine
	if _, err := vmvz.StartVNCServer(&dummy); err == nil {
		t.Fatal("expected error when neither WithVNCPassword nor WithVNCNoAuthentication is set")
	}
	if _, err := vmvz.StartVNCServer(&dummy, vmvz.WithVNCPassword("")); err == nil {
		t.Fatal("expected error for empty VNC password")
	}
}

func TestVNCServerLifecycle(t *testing.T) {
	if !vmvz.IsSupported() {
		t.Skip("Virtualization.framework not supported on this host")
	}

	tmpDir := t.TempDir()
	kernelPath := filepath.Join(tmpDir, "vmlinux")
	if err := os.WriteFile(kernelPath, make([]byte, 4096), 0o600); err != nil {
		t.Fatalf("write dummy kernel: %v", err)
	}

	bootLoader, err := vmvz.NewLinuxBootLoader(kernelPath)
	if err != nil {
		t.Fatalf("NewLinuxBootLoader: %v", err)
	}
	cfg, err := vmvz.NewVirtualMachineConfiguration(
		bootLoader,
		vmvz.VirtualMachineConfigurationMinimumAllowedCPUCount(),
		vmvz.VirtualMachineConfigurationMinimumAllowedMemorySize(),
	)
	if err != nil {
		t.Fatalf("NewVirtualMachineConfiguration: %v", err)
	}
	gfx, err := vmvz.NewVirtioGraphicsDeviceConfiguration()
	if err != nil {
		t.Fatalf("NewVirtioGraphicsDeviceConfiguration: %v", err)
	}
	scanout, err := vmvz.NewVirtioGraphicsScanoutConfiguration(1280, 720)
	if err != nil {
		t.Fatalf("NewVirtioGraphicsScanoutConfiguration: %v", err)
	}
	gfx.SetScanouts(scanout)
	cfg.SetGraphicsDevicesVirtualMachineConfiguration([]vmvz.GraphicsDeviceConfiguration{gfx})

	if _, err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	vm, err := vmvz.NewVirtualMachine(cfg)
	if err != nil {
		t.Fatalf("NewVirtualMachine: %v", err)
	}

	srv, err := vmvz.StartVNCServer(vm, vmvz.WithVNCPassword("testpass"))
	if err != nil {
		t.Fatalf("StartVNCServer: %v", err)
	}
	defer func() { _ = srv.Stop() }()

	port := srv.Port()
	if port == 0 {
		t.Fatal("expected non-zero ephemeral VNC port")
	}

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		t.Fatalf("dial VNC server on 127.0.0.1:%d: %v", port, err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	banner := make([]byte, 12)
	if _, err := io.ReadFull(conn, banner); err != nil {
		_ = conn.Close()
		t.Fatalf("read RFB banner: %v", err)
	}
	_ = conn.Close()
	if !strings.HasPrefix(string(banner), "RFB ") {
		t.Fatalf("unexpected RFB banner %q", string(banner))
	}

	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := srv.Stop(); err != nil {
		t.Fatalf("idempotent second Stop: %v", err)
	}
	if srv.Port() != 0 {
		t.Fatalf("expected Port() == 0 after Stop, got %d", srv.Port())
	}
}
