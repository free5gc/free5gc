package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
)

// TestCHFValidateSample: the sample chf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestCHFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "chf").CHF
	require.NoError(t, adapter.CHFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.NrfUri = "not a url"
	err := adapter.CHFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid NrfUri")
}
