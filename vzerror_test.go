package vmvz_test

import (
	"testing"

	"github.com/jaredfolkins/vmvz"
)

func TestErrorCodeString(t *testing.T) {
	t.Run("fundamental error code", func(t *testing.T) {
		cases := []struct {
			code vmvz.ErrorCode
			want string
		}{
			{
				code: vmvz.ErrorInternal,
				want: "ErrorInternal",
			},
			{
				code: vmvz.ErrorInvalidVirtualMachineConfiguration,
				want: "ErrorInvalidVirtualMachineConfiguration",
			},
			{
				code: vmvz.ErrorInvalidVirtualMachineState,
				want: "ErrorInvalidVirtualMachineState",
			},
			{
				code: vmvz.ErrorInvalidVirtualMachineStateTransition,
				want: "ErrorInvalidVirtualMachineStateTransition",
			},
			{
				code: vmvz.ErrorInvalidDiskImage,
				want: "ErrorInvalidDiskImage",
			},
			{
				code: vmvz.ErrorVirtualMachineLimitExceeded,
				want: "ErrorVirtualMachineLimitExceeded",
			},
			{
				code: vmvz.ErrorNetworkError,
				want: "ErrorNetworkError",
			},

			{
				code: vmvz.ErrorOutOfDiskSpace,
				want: "ErrorOutOfDiskSpace",
			},
			{
				code: vmvz.ErrorOperationCancelled,
				want: "ErrorOperationCancelled",
			},
			{
				code: vmvz.ErrorNotSupported,
				want: "ErrorNotSupported",
			},
		}
		for _, tc := range cases {
			got := tc.code.String()
			if tc.want != got {
				t.Fatalf("want %q but got %q", tc.want, got)
			}
		}
	})

	t.Run("macOS installation", func(t *testing.T) {
		cases := []struct {
			code vmvz.ErrorCode
			want string
		}{
			{
				code: vmvz.ErrorRestoreImageCatalogLoadFailed,
				want: "ErrorRestoreImageCatalogLoadFailed",
			},
			{
				code: vmvz.ErrorInvalidRestoreImageCatalog,
				want: "ErrorInvalidRestoreImageCatalog",
			},
			{
				code: vmvz.ErrorNoSupportedRestoreImagesInCatalog,
				want: "ErrorNoSupportedRestoreImagesInCatalog",
			},
			{
				code: vmvz.ErrorRestoreImageLoadFailed,
				want: "ErrorRestoreImageLoadFailed",
			},
			{
				code: vmvz.ErrorInvalidRestoreImage,
				want: "ErrorInvalidRestoreImage",
			},
			{
				code: vmvz.ErrorInstallationRequiresUpdate,
				want: "ErrorInstallationRequiresUpdate",
			},
			{
				code: vmvz.ErrorInstallationFailed,
				want: "ErrorInstallationFailed",
			},
		}
		for _, tc := range cases {
			got := tc.code.String()
			if tc.want != got {
				t.Fatalf("want %q but got %q", tc.want, got)
			}
		}
	})
}
