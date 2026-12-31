//go:build darwin

package vmvz

import (
	"errors"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/jaredfolkins/vmvz/internal/vzbridge"
)

// VNCServer exposes Apple Virtualization.framework's headless RFB/VNC server
// (_VZVNCServer) attached to a VirtualMachine's serial dispatch queue.
type VNCServer struct {
	ptr      unsafe.Pointer
	port     uint16
	stopOnce sync.Once
}

type vncServerConfig struct {
	port        uint16
	password    string
	hasPassword bool
	noAuth      bool
}

// VNCServerOption configures a headless VNCServer created by StartVNCServer.
type VNCServerOption func(*vncServerConfig)

// WithVNCPort requests a specific local TCP port for the VNC server.
// Port 0 (the default) lets the OS bind an ephemeral port.
func WithVNCPort(port uint16) VNCServerOption {
	return func(c *vncServerConfig) {
		c.port = port
	}
}

// WithVNCPassword enables VNC password authentication (RFB SecurityType 2).
func WithVNCPassword(password string) VNCServerOption {
	return func(c *vncServerConfig) {
		c.password = password
		c.hasPassword = true
		c.noAuth = false
	}
}

// WithVNCNoAuthentication explicitly disables VNC authentication (RFB SecurityType 1).
// Callers must pass either WithVNCPassword or WithVNCNoAuthentication.
func WithVNCNoAuthentication() VNCServerOption {
	return func(c *vncServerConfig) {
		c.password = ""
		c.hasPassword = false
		c.noAuth = true
	}
}

// StartVNCServer attaches and starts a headless VNC server on the given VirtualMachine.
// Callers must configure authentication via WithVNCPassword (non-empty) or
// explicitly opt into unauthenticated access via WithVNCNoAuthentication.
func StartVNCServer(vm *VirtualMachine, opts ...VNCServerOption) (*VNCServer, error) {
	if vm == nil {
		return nil, errors.New("vmvz: virtual machine must not be nil")
	}
	if err := macOSAvailable(12); err != nil {
		return nil, err
	}
	var cfg vncServerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if !cfg.hasPassword && !cfg.noAuth {
		return nil, errors.New("vmvz: VNC authentication mode required (use WithVNCPassword or WithVNCNoAuthentication)")
	}
	if cfg.hasPassword && cfg.password == "" {
		return nil, errors.New("vmvz: VNC password must not be empty")
	}

	srvPtr := vzbridge.NewVNCServer(vm, cfg.port, cfg.password, cfg.hasPassword)
	if srvPtr == nil {
		return nil, errors.New("vmvz: failed to create and start _VZVNCServer")
	}

	deadline := time.Now().Add(3 * time.Second)
	var boundPort uint16
	for {
		boundPort = vzbridge.VNCServerPort(srvPtr)
		if boundPort > 0 {
			break
		}
		if time.Now().After(deadline) {
			vzbridge.StopVNCServer(srvPtr)
			vzbridge.ReleaseObject(srvPtr)
			return nil, errors.New("vmvz: _VZVNCServer did not bind a local port within 3s")
		}
		time.Sleep(20 * time.Millisecond)
	}

	srv := &VNCServer{
		ptr:  srvPtr,
		port: boundPort,
	}
	runtime.SetFinalizer(srv, func(s *VNCServer) {
		_ = s.Stop()
	})
	return srv, nil
}

// Port returns the local TCP port the VNC server is listening on.
func (s *VNCServer) Port() uint16 {
	if s == nil {
		return 0
	}
	return s.port
}

// Stop stops the VNC server, detaches it from its VirtualMachine, and releases
// the underlying Objective-C object. Stop is safe to call multiple times.
func (s *VNCServer) Stop() error {
	if s == nil {
		return nil
	}
	s.stopOnce.Do(func() {
		runtime.SetFinalizer(s, nil)
		if s.ptr != nil {
			vzbridge.StopVNCServer(s.ptr)
			vzbridge.ReleaseObject(s.ptr)
			s.ptr = nil
		}
		s.port = 0
	})
	return nil
}
