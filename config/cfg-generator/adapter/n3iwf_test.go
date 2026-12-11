package adapter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	n3iwffactory "github.com/free5gc/n3iwf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

func newN3IWFConfig() *n3iwffactory.Config {
	return &n3iwffactory.Config{Configuration: &n3iwffactory.Configuration{
		N3IWFInfo: &n3iwffactory.N3IWFNFInfo{
			GlobalN3IWFID: &n3iwffactory.GlobalN3IWFID{PLMNID: &n3iwffactory.PLMNID{Mcc: "208", Mnc: "93"}, N3IWFID: 135},
			SupportedTAList: []n3iwffactory.SupportedTAItem{{
				TAC: "000001",
				BroadcastPLMNList: []n3iwffactory.BroadcastPLMNItem{{
					PLMNID: &n3iwffactory.PLMNID{Mcc: "208", Mnc: "93"},
					TAISliceSupportList: []n3iwffactory.SliceSupportItem{
						{SNSSAI: n3iwffactory.SNSSAIItem{SST: 1, SD: "010203"}},
						{SNSSAI: n3iwffactory.SNSSAIItem{SST: 1, SD: "112233"}},
					},
				}},
			}},
		},
	}}
}

func TestN3IWFApply(t *testing.T) {
	cfg := newN3IWFConfig()
	cfg.Configuration.N3IWFInfo.SupportedTAList[0].BroadcastPLMNList[0].PLMNID = nil
	r := &adapter.Recorder{}
	require.NoError(t, adapter.N3IWFAdapter{}.Apply(&global.Global{
		Plmn:    &models.PlmnId{Mcc: "001", Mnc: "01"},
		Tac:     ptr("00ABCD"),
		Snssais: []models.Snssai{{Sst: 2, Sd: "000001"}, {Sst: 1, Sd: "112233"}},
	}, cfg, r))

	info := cfg.Configuration.N3IWFInfo
	assert.Equal(t, n3iwffactory.PLMNID{Mcc: "001", Mnc: "01"}, *info.GlobalN3IWFID.PLMNID)
	assert.Equal(t, uint16(135), info.GlobalN3IWFID.N3IWFID, "n3iwfID kept")
	ta := info.SupportedTAList[0]
	assert.Equal(t, "00ABCD", ta.TAC)
	assert.Equal(t, n3iwffactory.PLMNID{Mcc: "001", Mnc: "01"}, *ta.BroadcastPLMNList[0].PLMNID, "missing plmnId created")
	assert.Equal(t, n3iwffactory.SNSSAIItem{SST: 2, SD: "000001"}, ta.BroadcastPLMNList[0].TAISliceSupportList[0].SNSSAI)
	assert.Equal(t, n3iwffactory.SNSSAIItem{SST: 1, SD: "112233"}, ta.BroadcastPLMNList[0].TAISliceSupportList[1].SNSSAI)
	assert.Contains(t, r.Changes, adapter.Change{
		NF:   adapter.N3IWF,
		Path: "n3iwfInformation.supportedTAList[0].broadcastPlmnList[0].taiSliceSupportList[0].snssai.sst",
		Old:  "1", New: "2",
	})
}

func TestN3IWFApplyEdgeCases(t *testing.T) {
	t.Run("snssai count mismatch changes nothing", func(t *testing.T) {
		cfg := newN3IWFConfig()
		r := &adapter.Recorder{}
		err := adapter.N3IWFAdapter{}.Apply(&global.Global{
			Plmn:    &models.PlmnId{Mcc: "001", Mnc: "01"},
			Snssais: []models.Snssai{{Sst: 1}},
		}, cfg, r)
		require.Error(t, err)
		assert.Empty(t, r.Changes)
		assert.Equal(t, newN3IWFConfig(), cfg)
	})

	t.Run("missing n3iwfInformation is skipped", func(t *testing.T) {
		cfg := &n3iwffactory.Config{Configuration: &n3iwffactory.Configuration{}}
		r := &adapter.Recorder{}
		require.NoError(t, adapter.N3IWFAdapter{}.Apply(&global.Global{
			Plmn:     &models.PlmnId{Mcc: "001", Mnc: "01"},
			Timeouts: &global.Timeouts{Idle: ptr(time.Minute), Ping: ptr(time.Second)},
		}, cfg, r))
		assert.Equal(t, []adapter.Change{{NF: adapter.N3IWF, Path: "idleTimeout", Old: "<unset>", New: "1m0s"}}, r.Changes,
			"only idleTimeout exists on N3IWF")
	})

	t.Run("missing global plmnId is created", func(t *testing.T) {
		cfg := newN3IWFConfig()
		cfg.Configuration.N3IWFInfo.GlobalN3IWFID.PLMNID = nil
		require.NoError(t, adapter.N3IWFAdapter{}.Apply(&global.Global{Plmn: &models.PlmnId{Mcc: "001", Mnc: "01"}}, cfg, &adapter.Recorder{}))
		assert.Equal(t, "001", cfg.Configuration.N3IWFInfo.GlobalN3IWFID.PLMNID.Mcc)
	})
}

// TestN3IWFValidateSample: the sample n3iwf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestN3IWFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "n3iwf").N3IWF
	require.NoError(t, adapter.N3IWFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.AMFSCTPAddresses[0].IPAddresses = []string{"not an ip"}
	err := adapter.N3IWFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Invalid AMFSCTPAddresses.IP")
}
