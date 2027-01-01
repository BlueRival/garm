package params

import (
	"testing"

	commonParams "github.com/cloudbase/garm-provider-common/params"
)

func TestCreateTemplateParamsOSType(t *testing.T) {
	for osType, valid := range map[commonParams.OSType]bool{
		commonParams.Linux:   true,
		commonParams.Windows: true,
		commonParams.Darwin:  true,
		commonParams.Unknown: false,
		"":                   false,
	} {
		p := CreateTemplateParams{Name: "t", Data: []byte("x"), OSType: osType, ForgeType: GithubEndpointType}
		if err := p.Validate(); (err == nil) != valid {
			t.Errorf("os type %q: valid should be %t, got error %v", osType, valid, err)
		}
	}
}
