package runner

import (
	"testing"

	"github.com/cloudbase/garm-provider-common/params"
)

func TestIsSupportedOSType(t *testing.T) {
	for osType, want := range map[params.OSType]bool{
		params.Linux:   true,
		params.Windows: true,
		params.Darwin:  true,
		params.Unknown: false,
	} {
		if got := IsSupportedOSType(osType); got != want {
			t.Errorf("IsSupportedOSType(%q) = %t, want %t", osType, got, want)
		}
	}
}
