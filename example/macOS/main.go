package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/jaredfolkins/vmvz"
)

var install bool
var nbdURL string
var asifDiskImage bool

func init() {
	flag.BoolVar(&install, "install", false, "run command as install mode")
	flag.StringVar(&nbdURL, "nbd-url", "", "nbd url (e.g. nbd+unix:///export?socket=nbd.sock)")
	flag.BoolVar(&asifDiskImage, "asif", false, "use ASIF disk image instead of raw")
}

func main() {
	flag.Parse()
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "failed to run: %v", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	if install {
		return installMacOS(ctx)
	}
	return runVM(ctx)
}

func runVM(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	platformConfig, err := createMacPlatformConfiguration()
	if err != nil {
		return err
	}
	config, err := setupVMConfiguration(ctx, platformConfig)
	if err != nil {
		return err
	}
	vm, err := vmvz.NewVirtualMachine(config)
	if err != nil {
		return err
	}

	nbdAttachment := retrieveNetworkBlockDeviceStorageDeviceAttachment(config.StorageDevices())
	if nbdAttachment != nil {
		connected := make(chan struct{}, 1)
		failures := make(chan error, 16)
		stopConnected, err := nbdAttachment.WasConnectedNotify(connected)
		if err != nil {
			return err
		}
		defer stopConnected()
		stopDidEncounterError, err := nbdAttachment.DidEncounterErrorNotify(failures)
		if err != nil {
			return err
		}
		defer stopDidEncounterError()
		go func() {
			for {
				select {
				case err := <-failures:
					log.Printf("NBD client error: %v", err)
				case <-connected:
					log.Println("NBD connected")
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	options, err := vmvz.NewMacGuestProvisioningOptions(
		"Guest User",
		"vzuser",
		"guest-password",
		vmvz.WithGuestAutomaticLogin(true),
		vmvz.WithGuestRemoteLogin(true))

	switch {
	case err == nil:
		err = vm.Start(vmvz.WithGuestProvisioningOptions(options))
	case errors.Is(err, vmvz.ErrUnsupportedOSVersion),
		errors.Is(err, vmvz.ErrBuildTargetOSVersion):
		err = vm.Start()
	}

	if err != nil {
		return err
	}

	errCh := make(chan error, 1)

	changed := make(chan vmvz.VirtualMachineState, 1)
	stopStateChanged, err := vm.StateChangedNotify(changed)
	if err != nil {
		return err
	}
	defer stopStateChanged()
	go func() {
		for {
			state := vm.State()
			if state == vmvz.VirtualMachineStateStopped || state == vmvz.VirtualMachineStateStopping {
				log.Println("stopped state")
				errCh <- nil
				return
			}
			if state == vmvz.VirtualMachineStateError {
				errCh <- fmt.Errorf("virtual machine entered error state")
				return
			}
			select {
			case <-changed:
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
		}
	}()

	// cleanup is this function is useful when finished graphic application.
	cleanup := func() {
		for i := 1; vm.CanRequestStop(); i++ {
			result, err := vm.RequestStop()
			log.Printf("sent stop request(%d): %t, %v", i, result, err)
			time.Sleep(time.Second * 3)
			if i > 3 {
				log.Println("call stop")
				if err := vm.Stop(); err != nil {
					log.Println("stop with error", err)
					return
				}
				// if err := vm.Pause(); err != nil {
				// 	log.Println("pause with error", err)
				// 	return
				// }
				// if err := vm.SaveMachineStateToPath("savestate"); err != nil {
				// 	log.Println("save state with error", err)
				// }
			}
		}
		log.Println("finished cleanup")
	}

	vm.StartGraphicApplication(960, 600, vmvz.WithWindowTitle("macOS"), vmvz.WithController(true))

	cleanup()

	return <-errCh
}

func computeCPUCount() uint {
	totalAvailableCPUs := runtime.NumCPU()
	virtualCPUCount := uint(totalAvailableCPUs - 1)
	if virtualCPUCount <= 1 {
		virtualCPUCount = 1
	}
	// TODO(codehex): use generics function when deprecated Go 1.17
	maxAllowed := vmvz.VirtualMachineConfigurationMaximumAllowedCPUCount()
	if virtualCPUCount > maxAllowed {
		virtualCPUCount = maxAllowed
	}
	minAllowed := vmvz.VirtualMachineConfigurationMinimumAllowedCPUCount()
	if virtualCPUCount < minAllowed {
		virtualCPUCount = minAllowed
	}
	return virtualCPUCount
}

func computeMemorySize() uint64 {
	// We arbitrarily choose 4GB.
	memorySize := uint64(4 * 1024 * 1024 * 1024)
	maxAllowed := vmvz.VirtualMachineConfigurationMaximumAllowedMemorySize()
	if memorySize > maxAllowed {
		memorySize = maxAllowed
	}
	minAllowed := vmvz.VirtualMachineConfigurationMinimumAllowedMemorySize()
	if memorySize < minAllowed {
		memorySize = minAllowed
	}
	return memorySize
}

func createBlockDeviceConfiguration(ctx context.Context, diskPath string) (*vmvz.VirtioBlockDeviceConfiguration, error) {
	// create disk image with 64 GiB
	if err := createDiskImage(ctx, diskPath, 64*1024*1024*1024); err != nil {
		if !os.IsExist(err) {
			return nil, fmt.Errorf("failed to create disk image: %w", err)
		}
	}

	attachment, err := vmvz.NewDiskImageStorageDeviceAttachment(
		diskPath,
		false,
	)
	if err != nil {
		return nil, err
	}
	return vmvz.NewVirtioBlockDeviceConfiguration(attachment)
}

func createNetworkBlockDeviceConfiguration(nbdURL string) (*vmvz.VirtioBlockDeviceConfiguration, error) {
	attachment, err := vmvz.NewNetworkBlockDeviceStorageDeviceAttachment(
		nbdURL,
		10*time.Second,
		false,
		vmvz.DiskSynchronizationModeFull,
	)
	if err != nil {
		return nil, err
	}
	return vmvz.NewVirtioBlockDeviceConfiguration(attachment)
}

func createGraphicsDeviceConfiguration() (*vmvz.MacGraphicsDeviceConfiguration, error) {
	graphicDeviceConfig, err := vmvz.NewMacGraphicsDeviceConfiguration()
	if err != nil {
		return nil, err
	}
	graphicsDisplayConfig, err := vmvz.NewMacGraphicsDisplayConfiguration(1920, 1200, 80)
	if err != nil {
		return nil, err
	}
	graphicDeviceConfig.SetDisplays(
		graphicsDisplayConfig,
	)
	return graphicDeviceConfig, nil
}

func createNetworkDeviceConfiguration() (*vmvz.VirtioNetworkDeviceConfiguration, error) {
	natAttachment, err := vmvz.NewNATNetworkDeviceAttachment()
	if err != nil {
		return nil, err
	}
	return vmvz.NewVirtioNetworkDeviceConfiguration(natAttachment)
}

func createKeyboardConfiguration() (vmvz.KeyboardConfiguration, error) {
	config, err := vmvz.NewMacKeyboardConfiguration()
	if err != nil {
		if errors.Is(err, vmvz.ErrUnsupportedOSVersion) {
			return vmvz.NewUSBKeyboardConfiguration()
		}
		return nil, err
	}
	return config, nil
}

func createAudioDeviceConfiguration() (*vmvz.VirtioSoundDeviceConfiguration, error) {
	audioConfig, err := vmvz.NewVirtioSoundDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create sound device configuration: %w", err)
	}
	inputStream, err := vmvz.NewVirtioSoundDeviceHostInputStreamConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create input stream configuration: %w", err)
	}
	outputStream, err := vmvz.NewVirtioSoundDeviceHostOutputStreamConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create output stream configuration: %w", err)
	}
	audioConfig.SetStreams(
		inputStream,
		outputStream,
	)
	return audioConfig, nil
}

func createMacPlatformConfiguration() (*vmvz.MacPlatformConfiguration, error) {
	auxiliaryStorage, err := vmvz.NewMacAuxiliaryStorage(GetAuxiliaryStoragePath())
	if err != nil {
		return nil, fmt.Errorf("failed to create a new mac auxiliary storage: %w", err)
	}
	hardwareModel, err := vmvz.NewMacHardwareModelWithDataPath(
		GetHardwareModelPath(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create a new hardware model: %w", err)
	}
	machineIdentifier, err := vmvz.NewMacMachineIdentifierWithDataPath(
		GetMachineIdentifierPath(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create a new machine identifier: %w", err)
	}
	return vmvz.NewMacPlatformConfiguration(
		vmvz.WithMacAuxiliaryStorage(auxiliaryStorage),
		vmvz.WithMacHardwareModel(hardwareModel),
		vmvz.WithMacMachineIdentifier(machineIdentifier),
	)
}

func setupVMConfiguration(ctx context.Context, platformConfig vmvz.PlatformConfiguration) (*vmvz.VirtualMachineConfiguration, error) {
	bootloader, err := vmvz.NewMacOSBootLoader()
	if err != nil {
		return nil, err
	}

	config, err := vmvz.NewVirtualMachineConfiguration(
		bootloader,
		computeCPUCount(),
		computeMemorySize(),
	)
	if err != nil {
		return nil, err
	}
	config.SetPlatformVirtualMachineConfiguration(platformConfig)
	graphicsDeviceConfig, err := createGraphicsDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create graphics device configuration: %w", err)
	}
	config.SetGraphicsDevicesVirtualMachineConfiguration([]vmvz.GraphicsDeviceConfiguration{
		graphicsDeviceConfig,
	})
	blockDeviceConfig, err := createBlockDeviceConfiguration(ctx, GetDiskImagePath())
	if err != nil {
		return nil, fmt.Errorf("failed to create block device configuration: %w", err)
	}
	sdconfigs := []vmvz.StorageDeviceConfiguration{blockDeviceConfig}
	if nbdURL != "" {
		ndbConfig, err := createNetworkBlockDeviceConfiguration(nbdURL)
		if err != nil {
			return nil, fmt.Errorf("failed to create network block device configuration: %w", err)
		}
		sdconfigs = append(sdconfigs, ndbConfig)
	}
	config.SetStorageDevicesVirtualMachineConfiguration(sdconfigs)

	networkDeviceConfig, err := createNetworkDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create network device configuration: %w", err)
	}
	config.SetNetworkDevicesVirtualMachineConfiguration([]*vmvz.VirtioNetworkDeviceConfiguration{
		networkDeviceConfig,
	})

	usbScreenPointingDevice, err := vmvz.NewUSBScreenCoordinatePointingDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create pointing device configuration: %w", err)
	}
	pointingDevices := []vmvz.PointingDeviceConfiguration{usbScreenPointingDevice}

	trackpad, err := vmvz.NewMacTrackpadConfiguration()
	if err == nil {
		pointingDevices = append(pointingDevices, trackpad)
	}
	config.SetPointingDevicesVirtualMachineConfiguration(pointingDevices)

	keyboardDeviceConfig, err := createKeyboardConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create keyboard device configuration: %w", err)
	}
	config.SetKeyboardsVirtualMachineConfiguration([]vmvz.KeyboardConfiguration{
		keyboardDeviceConfig,
	})

	audioDeviceConfig, err := createAudioDeviceConfiguration()
	if err != nil {
		return nil, fmt.Errorf("failed to create audio device configuration: %w", err)
	}
	config.SetAudioDevicesVirtualMachineConfiguration([]vmvz.AudioDeviceConfiguration{
		audioDeviceConfig,
	})

	validated, err := config.Validate()
	if err != nil {
		return nil, fmt.Errorf("failed to validate configuration: %w", err)
	}
	if !validated {
		return nil, fmt.Errorf("invalid configuration")
	}

	// If you want to try this one, you need to comment out a few of configs.
	//
	// if _, err := config.ValidateSaveRestoreSupport(); err != nil {
	// 	return nil, fmt.Errorf("failed to validate save restore configuration: %w", err)
	// }

	return config, nil
}

func retrieveNetworkBlockDeviceStorageDeviceAttachment(storages []vmvz.StorageDeviceConfiguration) *vmvz.NetworkBlockDeviceStorageDeviceAttachment {
	for _, storage := range storages {
		attachment := storage.Attachment()
		if nbdAttachment, ok := attachment.(*vmvz.NetworkBlockDeviceStorageDeviceAttachment); ok {
			return nbdAttachment
		}
	}
	return nil
}

func createDiskImage(ctx context.Context, diskpath string, size int64) error {
	if asifDiskImage {
		if err := vmvz.CreateSparseDiskImage(ctx, diskpath, size); err != nil {
			return err
		}
		return nil
	}

	if err := vmvz.CreateDiskImage(diskpath, size); err != nil {
		return err
	}
	return nil
}
