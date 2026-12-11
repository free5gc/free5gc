package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
)

func TestPCFRegistrationDnns(t *testing.T) {
	for _, dnns := range [][]string{nil, {"internet"}, {"ims", "iot"}} {
		cfg := &pcffactory.Config{Configuration: &pcffactory.Configuration{DnnList: []string{"legacy"}}}
		r := &adapter.Recorder{}
		require.NoError(t, adapter.PCFAdapter{}.Apply(&global.Global{Dnns: dnns}, cfg, r))
		assert.Empty(t, r.NotApplied)
		if dnns == nil {
			assert.Equal(t, []string{"legacy"}, cfg.GetDnnList())
			assert.Empty(t, r.Changes)
		} else {
			assert.Equal(t, dnns, cfg.GetDnnList())
			assert.Len(t, r.Changes, 1)
			want := cfg.Configuration.DnnList[0]
			dnns[0] = "mutated"
			assert.Equal(t, want, cfg.Configuration.DnnList[0], "global slice must not alias NF config")
		}
	}
}

// TestPCFValidateSample: the sample pcf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestPCFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "pcf").PCF
	require.NoError(t, adapter.PCFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.NrfUri = "not a url"
	err := adapter.PCFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid NrfUri")
}
