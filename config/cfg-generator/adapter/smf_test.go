package adapter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/openapi/models"
	smffactory "github.com/free5gc/smf/pkg/factory"
)

func newSMFConfig() *smffactory.Config {
	return &smffactory.Config{
		Configuration: &smffactory.Configuration{
			SmfName:  "SMF",
			PLMNList: []smffactory.PlmnID{{Mcc: "208", Mnc: "93"}},
			SNssaiInfo: []*smffactory.SnssaiInfoItem{{
				SNssai: &models.Snssai{Sst: 1, Sd: "010203"},
			}},
		},
	}
}

func TestSMFAdapterMetadata(t *testing.T) {
	assert.Equal(t, adapter.SMF, adapter.SMFAdapter{}.NF())
	assert.Equal(t, "smfcfg.yaml", adapter.SMFAdapter{}.FileName())
}

func TestSMFAdapterApplyPlmn(t *testing.T) {
	cfg := newSMFConfig()
	cfg.Configuration.PLMNList = append(cfg.Configuration.PLMNList, smffactory.PlmnID{Mcc: "208", Mnc: "94"})
	r := &adapter.Recorder{}

	require.NoError(t, adapter.SMFAdapter{}.Apply(
		&global.Global{Plmn: &models.PlmnId{Mcc: "466", Mnc: "01"}}, cfg, r))

	assert.Equal(t, []adapter.Change{
		{NF: adapter.SMF, Path: "plmnList[0].mcc", Old: "208", New: "466"},
		{NF: adapter.SMF, Path: "plmnList[0].mnc", Old: "93", New: "01"},
		{NF: adapter.SMF, Path: "plmnList[1].mcc", Old: "208", New: "466"},
		{NF: adapter.SMF, Path: "plmnList[1].mnc", Old: "94", New: "01"},
	}, r.Changes)
	assert.Equal(t, []smffactory.PlmnID{{Mcc: "466", Mnc: "01"}, {Mcc: "466", Mnc: "01"}},
		cfg.Configuration.PLMNList)
	assert.Equal(t, "010203", cfg.Configuration.SNssaiInfo[0].SNssai.Sd, "slices must be preserved")
}

func TestSMFAdapterApplyNoOp(t *testing.T) {
	cases := []struct {
		name string
		g    *global.Global
	}{
		{name: "nil global", g: nil},
		{name: "plmn not provided", g: &global.Global{}},
		{name: "same plmn as config", g: &global.Global{Plmn: &models.PlmnId{Mcc: "208", Mnc: "93"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newSMFConfig()
			r := &adapter.Recorder{}
			require.NoError(t, adapter.SMFAdapter{}.Apply(tc.g, cfg, r))
			assert.Empty(t, r.Changes)
			assert.Equal(t, newSMFConfig(), cfg)
		})
	}
}

func TestSMFAdapterApplyEmptyPlmnListStaysEmpty(t *testing.T) {
	// plmnList is optional in SMF; the adapter keeps entries, it does not
	// invent them.
	cfg := newSMFConfig()
	cfg.Configuration.PLMNList = nil
	r := &adapter.Recorder{}
	require.NoError(t, adapter.SMFAdapter{}.Apply(
		&global.Global{Plmn: &models.PlmnId{Mcc: "466", Mnc: "01"}}, cfg, r))
	assert.Empty(t, r.Changes)
	assert.Nil(t, cfg.Configuration.PLMNList)
}

func TestSMFAdapterApplyMissingConfiguration(t *testing.T) {
	err := adapter.SMFAdapter{}.Apply(
		&global.Global{Plmn: &models.PlmnId{Mcc: "466", Mnc: "92"}},
		&smffactory.Config{}, &adapter.Recorder{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configuration block is missing")
}

func TestSMFAdapterValidate(t *testing.T) {
	assert.Error(t, adapter.SMFAdapter{}.Validate(&smffactory.Config{}))
}

var (
	sliceA = models.Snssai{Sst: 1, Sd: "010203"}
	sliceB = models.Snssai{Sst: 1, Sd: "112233"}
)

func snssaiPtr(s models.Snssai) *models.Snssai { return &s }

// newFullSMFConfig is shaped like the sample smfcfg.yaml, with a second UPF
// ("AUPF", sorted before "UPF") to exercise deterministic map traversal.
func newFullSMFConfig() *smffactory.Config {
	upfInfos := func() []*smffactory.SnssaiUpfInfoItem {
		return []*smffactory.SnssaiUpfInfoItem{
			{SNssai: snssaiPtr(sliceA), DnnUpfInfoList: []*smffactory.DnnUpfInfoItem{{Dnn: "internet"}}},
			{SNssai: snssaiPtr(sliceB), DnnUpfInfoList: []*smffactory.DnnUpfInfoItem{{Dnn: "internet"}}},
		}
	}
	return &smffactory.Config{
		Configuration: &smffactory.Configuration{
			SmfName:  "SMF",
			Sbi:      &smffactory.Sbi{Scheme: "http"},
			NrfUri:   "http://127.0.0.10:8000",
			PLMNList: []smffactory.PlmnID{{Mcc: "208", Mnc: "93"}},
			SNssaiInfo: []*smffactory.SnssaiInfoItem{
				{SNssai: snssaiPtr(sliceA), DnnInfos: []*smffactory.SnssaiDnnInfoItem{{Dnn: "internet"}}},
				{SNssai: snssaiPtr(sliceB), DnnInfos: []*smffactory.SnssaiDnnInfoItem{{Dnn: "internet"}}},
			},
			UserPlaneInformation: smffactory.UserPlaneInformation{
				UPNodes: map[string]*smffactory.UPNode{
					"gNB1": {Type: "AN"},
					"UPF": {
						Type:        "UPF",
						SNssaiInfos: upfInfos(),
						InterfaceUpfInfoList: []*smffactory.InterfaceUpfInfoItem{
							{InterfaceType: "N3", NetworkInstances: []string{"internet"}},
						},
					},
					"AUPF": {
						Type:        "UPF",
						SNssaiInfos: upfInfos(),
						InterfaceUpfInfoList: []*smffactory.InterfaceUpfInfoItem{
							{InterfaceType: "N9", NetworkInstances: []string{"internet", "transport"}},
						},
					},
				},
				Links: []*smffactory.UPLink{{A: "gNB1", B: "AUPF"}, {A: "AUPF", B: "UPF"}},
			},
			IdleTimeout:     ptr(60 * time.Second),
			ReadIdleTimeout: ptr(60 * time.Second),
			PingTimeout:     ptr(15 * time.Second),
		},
		Logger: &smffactory.Logger{Enable: true, Level: "info"},
	}
}

func applySMF(t *testing.T, g *global.Global, cfg *smffactory.Config) []adapter.Change {
	t.Helper()
	r := &adapter.Recorder{}
	require.NoError(t, adapter.SMFAdapter{}.Apply(g, cfg, r))
	return r.Changes
}

func TestSMFApplySnssaiKeepsSessionAndUserPlaneAligned(t *testing.T) {
	cfg := newFullSMFConfig()
	newA, newB := models.Snssai{Sst: 1, Sd: "000001"}, models.Snssai{Sst: 1, Sd: "000002"}
	changes := applySMF(t, &global.Global{Snssais: []models.Snssai{newA, newB}}, cfg)

	c := cfg.Configuration
	assert.Equal(t, newA, *c.SNssaiInfo[0].SNssai)
	assert.Equal(t, newB, *c.SNssaiInfo[1].SNssai)
	for _, name := range []string{"UPF", "AUPF"} {
		infos := c.UserPlaneInformation.UPNodes[name].SNssaiInfos
		assert.Equal(t, newA, *infos[0].SNssai, name)
		assert.Equal(t, newB, *infos[1].SNssai, name)
	}
	// 2 snssaiInfos + 2 nodes x 2 sNssaiUpfInfos, sd only.
	assert.Len(t, changes, 6)
	assert.Equal(t, "snssaiInfos[0].sNssai.sd", changes[0].Path)
	assert.Equal(t, "userplaneInformation.upNodes.AUPF.sNssaiUpfInfos[0].sNssai.sd", changes[2].Path,
		"nodes visited in sorted order")
	assert.Equal(t, "userplaneInformation.upNodes.UPF.sNssaiUpfInfos[1].sNssai.sd", changes[5].Path)
}

func TestSMFApplyIsDeterministic(t *testing.T) {
	g := &global.Global{
		Snssais: []models.Snssai{{Sst: 2, Sd: "000001"}, {Sst: 2, Sd: "000002"}},
		Dnns:    []string{"ims"},
	}
	want := applySMF(t, g, newFullSMFConfig())
	for i := 0; i < 20; i++ {
		assert.Equal(t, want, applySMF(t, g, newFullSMFConfig()), "run %d", i)
	}
}

func TestSMFApplySnssaiOnlyInUserPlaneIsCollectedLast(t *testing.T) {
	cfg := newFullSMFConfig()
	extra := models.Snssai{Sst: 3, Sd: "333333"}
	upf := cfg.Configuration.UserPlaneInformation.UPNodes["UPF"]
	upf.SNssaiInfos = append(upf.SNssaiInfos, &smffactory.SnssaiUpfInfoItem{SNssai: snssaiPtr(extra)})

	// Distinct order: sliceA, sliceB (snssaiInfos), then extra (UPF node).
	r := &adapter.Recorder{}
	err := adapter.SMFAdapter{}.Apply(&global.Global{Snssais: []models.Snssai{sliceA, sliceB}}, cfg, r)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has 3 distinct value(s)")

	g := &global.Global{Snssais: []models.Snssai{sliceA, sliceB, {Sst: 4, Sd: "444444"}}}
	applySMF(t, g, cfg)
	assert.Equal(t, models.Snssai{Sst: 4, Sd: "444444"}, *upf.SNssaiInfos[2].SNssai)
}

func TestSMFApplyFollowsAMFAnchor(t *testing.T) {
	newA, newB := models.Snssai{Sst: 1, Sd: "000001"}, models.Snssai{Sst: 1, Sd: "000002"}
	// AMF lists the slices in the opposite order of SMF's snssaiInfos.
	anchor := &adapter.SliceAnchor{Snssais: []models.Snssai{sliceB, sliceA}, Dnns: []string{"internet"}}
	g := &global.Global{Snssais: []models.Snssai{newA, newB}, Dnns: []string{"ims"}}

	t.Run("renames by value", func(t *testing.T) {
		cfg := newFullSMFConfig()
		require.NoError(t, adapter.SMFAdapter{Anchor: anchor}.Apply(g, cfg, &adapter.Recorder{}))
		c := cfg.Configuration
		assert.Equal(t, newB, *c.SNssaiInfo[0].SNssai, "sliceA is AMF's second slice")
		assert.Equal(t, newA, *c.SNssaiInfo[1].SNssai, "sliceB is AMF's first slice")
		assert.Equal(t, newB, *c.UserPlaneInformation.UPNodes["UPF"].SNssaiInfos[0].SNssai)
		assert.Equal(t, "ims", c.SNssaiInfo[0].DnnInfos[0].Dnn)
	})

	t.Run("slice not in AMF", func(t *testing.T) {
		cfg := newFullSMFConfig()
		r := &adapter.Recorder{}
		only := &adapter.SliceAnchor{Snssais: []models.Snssai{sliceA, {Sst: 9}}}
		err := adapter.SMFAdapter{Anchor: only}.Apply(&global.Global{Snssais: []models.Snssai{newA, newB}}, cfg, r)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "which is neither in amf plmnSupportList[*].snssaiList nor in global snssaiList")
		assert.Empty(t, r.Changes)
	})
}

func TestSMFApplyDnn(t *testing.T) {
	cfg := newFullSMFConfig()
	changes := applySMF(t, &global.Global{Dnns: []string{"ims"}}, cfg)

	c := cfg.Configuration
	for _, info := range c.SNssaiInfo {
		assert.Equal(t, "ims", info.DnnInfos[0].Dnn)
	}
	for _, name := range []string{"UPF", "AUPF"} {
		node := c.UserPlaneInformation.UPNodes[name]
		for _, s := range node.SNssaiInfos {
			assert.Equal(t, "ims", s.DnnUpfInfoList[0].Dnn, name)
		}
	}
	assert.Equal(t, []string{"ims"}, c.UserPlaneInformation.UPNodes["UPF"].InterfaceUpfInfoList[0].NetworkInstances)
	assert.Equal(t, []string{"ims", "transport"},
		c.UserPlaneInformation.UPNodes["AUPF"].InterfaceUpfInfoList[0].NetworkInstances,
		"network instance that is not a DNN is kept")
	// 2 dnnInfos + 2 nodes x 2 dnnUpfInfoList + 2 networkInstances.
	assert.Len(t, changes, 8)
}

func TestSMFApplyValueMappingMismatchChangesNothing(t *testing.T) {
	cfg := newFullSMFConfig()
	r := &adapter.Recorder{}
	err := adapter.SMFAdapter{}.Apply(&global.Global{
		Plmn: &models.PlmnId{Mcc: "466", Mnc: "92"},
		Dnns: []string{"a", "b"},
	}, cfg, r)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global dnnList has 2 entries but smf snssaiInfos/userplaneInformation has 1 distinct value(s) [internet]")
	assert.Empty(t, r.Changes)
	assert.Equal(t, newFullSMFConfig(), cfg)
}

func TestSMFApplyCommonFields(t *testing.T) {
	cfg := newFullSMFConfig()
	changes := applySMF(t, &global.Global{
		Nrf:       &global.NrfRef{Scheme: "http", Host: "nrf.local", Port: 8000},
		SbiScheme: ptr("http"), // same: not recorded
		Logger:    &global.Logger{Enable: ptr(false)},
		Timeouts:  &global.Timeouts{ReadIdle: ptr(2 * time.Minute)},
	}, cfg)

	assert.Equal(t, []adapter.Change{
		{NF: adapter.SMF, Path: "logger.enable", Old: "true", New: "false"},
		{NF: adapter.SMF, Path: "readIdleTimeout", Old: "1m0s", New: "2m0s"},
		{NF: adapter.SMF, Path: "nrfUri", Old: "http://127.0.0.10:8000", New: "http://nrf.local:8000"},
	}, changes)
}

func TestSMFApplyToleratesNilEntries(t *testing.T) {
	cfg := newFullSMFConfig()
	c := cfg.Configuration
	c.SNssaiInfo = append(c.SNssaiInfo, nil, &smffactory.SnssaiInfoItem{DnnInfos: []*smffactory.SnssaiDnnInfoItem{nil}})
	c.UserPlaneInformation.UPNodes["nilnode"] = nil
	upf := c.UserPlaneInformation.UPNodes["UPF"]
	upf.SNssaiInfos = append(upf.SNssaiInfos, nil, &smffactory.SnssaiUpfInfoItem{DnnUpfInfoList: []*smffactory.DnnUpfInfoItem{nil}})
	upf.InterfaceUpfInfoList = append(upf.InterfaceUpfInfoList, nil)

	changes := applySMF(t, &global.Global{
		Snssais: []models.Snssai{{Sst: 1, Sd: "000001"}, {Sst: 1, Sd: "000002"}},
		Dnns:    []string{"ims"},
	}, cfg)
	assert.NotEmpty(t, changes)
}

func TestSMFApplyMissingLoggerAndSbi(t *testing.T) {
	cfg := newFullSMFConfig()
	cfg.Logger = nil
	cfg.Configuration.Sbi = nil

	changes := applySMF(t, &global.Global{SbiScheme: ptr("https"), Logger: &global.Logger{Level: ptr("error")}}, cfg)
	assert.Nil(t, cfg.Configuration.Sbi, "no sbi block, sbiScheme skipped")
	require.NotNil(t, cfg.Logger)
	assert.Equal(t, "error", cfg.Logger.Level)
	assert.Equal(t, []adapter.Change{{NF: adapter.SMF, Path: "logger.level", Old: "", New: "error"}}, changes)
}

// TestSMFValidateSample: the sample smf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestSMFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "smf").SMF
	require.NoError(t, adapter.SMFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.PLMNList[0].Mcc = "1"
	err := adapter.SMFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid mcc")
}
