package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ausffactory "github.com/free5gc/ausf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/openapi/models"
)

func TestAUSFOnlyFirstPlmn(t *testing.T) {
	cfg := &ausffactory.Config{Configuration: &ausffactory.Configuration{
		PlmnSupportList: []models.PlmnId{{Mcc: "208", Mnc: "93"}, {Mcc: "123", Mnc: "45"}},
	}}
	r := &adapter.Recorder{}
	require.NoError(t, adapter.AUSFAdapter{}.Apply(&global.Global{Plmn: &models.PlmnId{Mcc: "001", Mnc: "01"}}, cfg, r))

	assert.Equal(t, []models.PlmnId{{Mcc: "001", Mnc: "01"}, {Mcc: "123", Mnc: "45"}}, cfg.Configuration.PlmnSupportList)
	assert.Len(t, r.Changes, 2)

	empty := &ausffactory.Config{Configuration: &ausffactory.Configuration{}}
	r = &adapter.Recorder{}
	require.NoError(t, adapter.AUSFAdapter{}.Apply(&global.Global{Plmn: &models.PlmnId{Mcc: "001", Mnc: "01"}}, empty, r))
	assert.Empty(t, r.Changes, "no PLMN entry to change; AUSF Validate reports it")
}

// TestAUSFValidateSample: the sample ausf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestAUSFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "ausf").AUSF
	require.NoError(t, adapter.AUSFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.NrfUri = "not a url"
	err := adapter.AUSFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid NrfUri")
}
