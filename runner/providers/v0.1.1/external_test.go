//go:build testing
// +build testing

package v011

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm/config"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common"
)

// Every command that acts on a runner tells the provider which pool or scale set it belongs to.
func TestProviderGetsPoolIDAndExtraSpecs(t *testing.T) {
	dir := t.TempDir()
	received := filepath.Join(dir, "received")
	program := filepath.Join(dir, "provider")
	script := "#!/bin/sh\necho \"$GARM_COMMAND $GARM_POOL_ID $GARM_POOL_EXTRASPECS\" >> " + received + "\n" +
		"[ \"$GARM_COMMAND\" = GetInstance ] && echo '{\"provider_id\":\"1\",\"name\":\"runner\",\"os_type\":\"linux\",\"os_arch\":\"amd64\",\"status\":\"running\"}'\nexit 0\n"
	require.NoError(t, os.WriteFile(program, []byte(script), 0o700)) //nolint:gosec // The provider must be executable.

	provider, err := NewProvider(context.Background(), &config.Provider{
		Name:         "test",
		ProviderType: params.ExternalProvider,
		External:     config.External{ProviderExecutable: program, InterfaceVersion: common.Version011},
	}, "controller")
	require.NoError(t, err)

	base := common.ProviderBaseParams{
		PoolInfo:   params.Pool{ID: "pool-of-the-scale-set", ExtraSpecs: json.RawMessage(`{"a":1}`)},
		ScaleSetID: 7,
	}
	ctx := context.Background()
	require.NoError(t, provider.DeleteInstance(ctx, "1", common.DeleteInstanceParams{DeleteInstanceV011: common.DeleteInstanceV011Params{ProviderBaseParams: base}}))
	instance, err := provider.GetInstance(ctx, "1", common.GetInstanceParams{GetInstanceV011: common.GetInstanceV011Params{ProviderBaseParams: base}})
	require.NoError(t, err)
	require.Equal(t, commonParams.InstanceRunning, instance.Status)
	require.NoError(t, provider.Stop(ctx, "1", common.StopParams{StopV011: common.StopV011Params{ProviderBaseParams: base}}))
	require.NoError(t, provider.Start(ctx, "1", common.StartParams{StartV011: common.StartV011Params{ProviderBaseParams: base}}))

	data, err := os.ReadFile(received)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	require.Len(t, lines, 4)
	for _, line := range lines {
		require.True(t, strings.HasSuffix(line, " pool-of-the-scale-set eyJhIjoxfQ=="), line)
	}

	// The metrics keep a scale set apart from a pool.
	require.Equal(t, opLabels{scaleSetID: "7"}, labelsFromBase(base))
	require.Equal(t, opLabels{poolID: "pool"}, labelsFromBase(common.ProviderBaseParams{PoolInfo: params.Pool{ID: "pool"}}))
}
