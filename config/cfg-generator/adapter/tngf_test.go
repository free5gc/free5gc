package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/openapi/models"
	tngfcontext "github.com/free5gc/tngf/pkg/context"
	tngffactory "github.com/free5gc/tngf/pkg/factory"
)

func newTNGFConfig(ssts ...string) *tngffactory.Config {
	slices := []tngfcontext.SliceSupportItem{}
	sds := []string{"010203", "112233", "445566"}
	for i, sst := range ssts {
		slices = append(slices, tngfcontext.SliceSupportItem{SNSSAI: tngfcontext.SNSSAIItem{SST: sst, SD: sds[i]}})
	}
	return &tngffactory.Config{Configuration: &tngffactory.Configuration{
		TNGFInfo: tngfcontext.TNGFNFInfo{
			GlobalTNGFID: tngfcontext.GlobalTNGFID{PLMNID: tngfcontext.PLMNID{Mcc: "208", Mnc: "93"}, TNGFID: 135},
			SupportedTAList: []tngfcontext.SupportedTAItem{{
				TAC: "000001",
				BroadcastPLMNList: []tngfcontext.BroadcastPLMNItem{{
					PLMNID:              tngfcontext.PLMNID{Mcc: "208", Mnc: "93"},
					TAISliceSupportList: slices,
				}},
			}},
		},
	}}
}

func TestTNGFApplySstConversion(t *testing.T) {
	cfg := newTNGFConfig("1", "1")
	r := &adapter.Recorder{}
	require.NoError(t, adapter.TNGFAdapter{}.Apply(&global.Global{
		Plmn:    &models.PlmnId{Mcc: "001", Mnc: "01"},
		Tac:     ptr("00ABCD"),
		Snssais: []models.Snssai{{Sst: 1, Sd: "000001"}, {Sst: 10, Sd: "000002"}},
	}, cfg, r))

	info := cfg.Configuration.TNGFInfo
	assert.Equal(t, tngfcontext.PLMNID{Mcc: "001", Mnc: "01"}, info.GlobalTNGFID.PLMNID)
	ta := info.SupportedTAList[0]
	assert.Equal(t, "00ABCD", ta.TAC)
	assert.Equal(t, tngfcontext.PLMNID{Mcc: "001", Mnc: "01"}, ta.BroadcastPLMNList[0].PLMNID)
	assert.Equal(t, tngfcontext.SNSSAIItem{SST: "1", SD: "000001"}, ta.BroadcastPLMNList[0].TAISliceSupportList[0].SNSSAI)
	assert.Equal(t, tngfcontext.SNSSAIItem{SST: "A", SD: "000002"}, ta.BroadcastPLMNList[0].TAISliceSupportList[1].SNSSAI,
		"SST 10 is written as one uppercase hex digit")
	assert.Contains(t, r.Changes, adapter.Change{
		NF:   adapter.TNGF,
		Path: "TNGFInformation.SupportedTAList[0].BroadcastPLMNList[0].TAISliceSupportList[1].SNSSAI.sst",
		Old:  "1", New: "A",
	})
}

func TestTNGFApplyErrorsChangeNothing(t *testing.T) {
	cases := []struct {
		name    string
		cfg     *tngffactory.Config
		g       *global.Global
		wantErr string
	}{
		{
			name:    "global SST above 15",
			cfg:     newTNGFConfig("1", "1"),
			g:       &global.Global{Snssais: []models.Snssai{{Sst: 1, Sd: "000001"}, {Sst: 16, Sd: "000002"}}},
			wantErr: "global SST 16 cannot be represented by TNGF",
		},
		{
			name:    "existing SST is not one hex digit",
			cfg:     newTNGFConfig("1", "10"),
			g:       &global.Global{},
			wantErr: `invalid TNGF SST "10"`,
		},
		{
			name:    "existing SST is not hex",
			cfg:     newTNGFConfig("G"),
			g:       &global.Global{},
			wantErr: `invalid TNGF SST "G"`,
		},
		{
			name:    "count mismatch",
			cfg:     newTNGFConfig("1", "1"),
			g:       &global.Global{Snssais: []models.Snssai{{Sst: 1}}},
			wantErr: "global snssaiList has 1 entries but tngf SupportedTAList has 2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.g.Plmn = &models.PlmnId{Mcc: "001", Mnc: "01"} // would change if applied
			r := &adapter.Recorder{}
			err := adapter.TNGFAdapter{}.Apply(tc.g, tc.cfg, r)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
			assert.Empty(t, r.Changes)
			assert.Equal(t, "208", tc.cfg.Configuration.TNGFInfo.GlobalTNGFID.PLMNID.Mcc)
		})
	}
}

func TestTNGFValidateChecksVersion(t *testing.T) {
	cfg := newTNGFConfig("1")
	cfg.Info = &tngffactory.Info{Version: "9.9.9"}
	err := adapter.TNGFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `info.version must be "1.0.3"`)
}

// TestTNGFValidateSample: the sample tngf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestTNGFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "tngf").TNGF
	require.NoError(t, adapter.TNGFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Info.Version = "9.9.9"
	err := adapter.TNGFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "info.version must be")
}
