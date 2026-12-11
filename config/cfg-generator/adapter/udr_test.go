package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
)

// TestUDRValidateSample: the sample udr block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestUDRValidateSample(t *testing.T) {
	cfg := sampleInput(t, "udr").UDR
	require.NoError(t, adapter.UDRAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.NrfUri = "not a url"
	err := adapter.UDRAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid NrfUri")
}
