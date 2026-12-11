package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
)

// The write itself is checked through the PCF loader by
// TestIntegrationRegistrationSettingsReachNFLoaders; this keeps what the
// integration tests cannot see.
func TestPCFRegistrationDnns(t *testing.T) {
	t.Run("not provided keeps the NF value", func(t *testing.T) {
		cfg := &pcffactory.Config{Configuration: &pcffactory.Configuration{DnnList: []string{"legacy"}}}
		r := &adapter.Recorder{}
		require.NoError(t, adapter.PCFAdapter{}.Apply(&global.Global{}, cfg, r))
		assert.Equal(t, []string{"legacy"}, cfg.GetDnnList())
		assert.Empty(t, r.Changes)
	})

	t.Run("global list is copied, not aliased", func(t *testing.T) {
		dnns := []string{"ims", "iot"}
		cfg := &pcffactory.Config{Configuration: &pcffactory.Configuration{DnnList: []string{"legacy"}}}
		require.NoError(t, adapter.PCFAdapter{}.Apply(&global.Global{Dnns: dnns}, cfg, &adapter.Recorder{}))
		dnns[0] = "mutated"
		assert.Equal(t, []string{"ims", "iot"}, cfg.GetDnnList())
	})
}
