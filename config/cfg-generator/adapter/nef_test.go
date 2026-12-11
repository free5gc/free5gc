package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
)

// TestNEFValidateSample: the sample nef block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestNEFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "nef").NEF
	require.NoError(t, adapter.NEFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.Sbi.Port = 70000
	err := adapter.NEFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid Port")
}
