package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSplitLabels(t *testing.T) {
	for list, want := range map[string][]string{
		"":                 {},
		" , ":              {},
		"ubuntu":           {"ubuntu"},
		"ubuntu, gpu,,x64": {"ubuntu", "gpu", "x64"},
	} {
		require.Equal(t, want, splitLabels(list), "%q", list)
	}
}
