package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	amffactory "github.com/free5gc/amf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

func TestNSSFNrfPrefixAndPlmn(t *testing.T) {
	cfg := &nssffactory.Config{Configuration: &nssffactory.Configuration{
		Sbi:               &nssffactory.Sbi{Scheme: models.UriScheme_HTTP},
		NrfUri:            "http://127.0.0.10:8000",
		SupportedPlmnList: []models.PlmnId{{Mcc: "208", Mnc: "93"}},
		SupportedNssaiInPlmnList: []nssffactory.SupportedNssaiInPlmn{
			{PlmnId: &models.PlmnId{Mcc: "208", Mnc: "93"}},
			{PlmnId: nil},
		},
		NsiList: []nssffactory.NsiConfig{{NsiInformationList: []models.Nssf_NSSel_NsiInformation{
			{NrfId: "http://127.0.0.10:8000/nnrf-nfm/v1/nf-instances"},
			{NrfId: "http://127.0.0.10:80001/other"},
		}}},
		AmfSetList: []nssffactory.AmfSetConfig{
			{NrfAmfSet: "http://127.0.0.10:8000/nnrf-nfm/v1/nf-instances"},
			{NrfAmfSet: "http://localhost:8084/nnrf-nfm/v1/nf-instances"},
			{NrfAmfSet: ""},
		},
	}}
	r := &adapter.Recorder{}
	require.NoError(t, adapter.NSSFAdapter{}.Apply(&global.Global{
		Plmn:      &models.PlmnId{Mcc: "001", Mnc: "01"},
		Nrf:       &global.NrfRef{Scheme: "https", Host: "nrf", Port: 443},
		SbiScheme: ptr("https"),
	}, cfg, r))

	c := cfg.Configuration
	assert.Equal(t, "https://nrf:443", c.NrfUri)
	assert.Equal(t, models.UriScheme_HTTPS, c.Sbi.Scheme)
	assert.Equal(t, models.PlmnId{Mcc: "001", Mnc: "01"}, c.SupportedPlmnList[0])
	assert.Equal(t, models.PlmnId{Mcc: "001", Mnc: "01"}, *c.SupportedNssaiInPlmnList[0].PlmnId)
	assert.Nil(t, c.SupportedNssaiInPlmnList[1].PlmnId, "missing plmnId is not invented")
	assert.Equal(t, "https://nrf:443/nnrf-nfm/v1/nf-instances", c.NsiList[0].NsiInformationList[0].NrfId)
	assert.Equal(t, "http://127.0.0.10:80001/other", c.NsiList[0].NsiInformationList[1].NrfId,
		"a longer port is not a URI prefix match")
	assert.Equal(t, "https://nrf:443/nnrf-nfm/v1/nf-instances", c.AmfSetList[0].NrfAmfSet)
	assert.Equal(t, "http://localhost:8084/nnrf-nfm/v1/nf-instances", c.AmfSetList[1].NrfAmfSet, "other NRF kept")
	assert.Equal(t, "", c.AmfSetList[2].NrfAmfSet)
}

func TestNSSFNrfPrefixSkippedWhenNrfUriEmpty(t *testing.T) {
	cfg := &nssffactory.Config{Configuration: &nssffactory.Configuration{
		AmfSetList: []nssffactory.AmfSetConfig{{NrfAmfSet: "http://x/nnrf"}},
	}}
	require.NoError(t, adapter.NSSFAdapter{}.Apply(&global.Global{
		Nrf: &global.NrfRef{Scheme: "http", Host: "nrf", Port: 1},
	}, cfg, &adapter.Recorder{}))
	assert.Equal(t, "http://x/nnrf", cfg.Configuration.AmfSetList[0].NrfAmfSet)
	assert.Equal(t, "http://nrf:1", cfg.Configuration.NrfUri)
}

func TestNSSFValidateAddsMissingChecks(t *testing.T) {
	err := adapter.NSSFAdapter{}.Validate(&nssffactory.Config{
		Info:          &nssffactory.Info{Version: "1.0.2"},
		Configuration: &nssffactory.Configuration{NrfUri: "not a url"},
		Logger:        &nssffactory.Logger{Level: "info"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configuration.sbi is required")
	assert.Contains(t, err.Error(), `configuration.nrfUri "not a url" must be an absolute URL`)
	assert.Contains(t, err.Error(), "configuration.serviceNameList is required")

	err = adapter.NSSFAdapter{}.Validate(&nssffactory.Config{
		Configuration: &nssffactory.Configuration{Sbi: &nssffactory.Sbi{Scheme: "ftp"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `configuration.sbi.scheme "ftp" must be http or https`)
}

var (
	homePlmn    = models.PlmnId{Mcc: "208", Mnc: "93"}
	foreignPlmn = models.PlmnId{Mcc: "466", Mnc: "92"}
	partnerPlmn = models.PlmnId{Mcc: "310", Mnc: "560"}

	oldA  = models.Snssai{Sst: 1, Sd: "010203"}
	oldB  = models.Snssai{Sst: 1, Sd: "112233"}
	demo  = models.Snssai{Sst: 2, Sd: "000001"}
	newA  = models.Snssai{Sst: 1, Sd: "0000AA"}
	newB  = models.Snssai{Sst: 3, Sd: "0000BB"}
	homeA = &adapter.SliceAnchor{Plmn: &homePlmn, Snssais: []models.Snssai{oldA, oldB}}
)

func ext(s models.Snssai) models.ExtSnssai { return models.ExtSnssai{Sst: s.Sst, Sd: s.Sd} }

func tai(p models.PlmnId) *models.Tai {
	return &models.Tai{PlmnId: &models.PlmnId{Mcc: p.Mcc, Mnc: p.Mnc}, Tac: "000001"}
}

func snssai(s models.Snssai) *models.Snssai { return &s }

func availability(p models.PlmnId, list ...models.ExtSnssai) []models.Nssf_NSSAIAvail_SupportedNssaiAvailabilityData {
	return []models.Nssf_NSSAIAvail_SupportedNssaiAvailabilityData{{Tai: tai(p), SupportedSnssaiList: list}}
}

// nssfSample mirrors the shape of the sample NSSF block: the deployment's
// slices next to demo slices, foreign TAs and roaming mappings.
func nssfSample() *nssffactory.Config {
	wildcard := models.ExtSnssai{Sst: 1, Sd: "010203", WildcardSd: true}
	return &nssffactory.Config{Configuration: &nssffactory.Configuration{
		SupportedPlmnList: []models.PlmnId{homePlmn},
		SupportedNssaiInPlmnList: []nssffactory.SupportedNssaiInPlmn{
			{PlmnId: &models.PlmnId{Mcc: "208", Mnc: "93"}, SupportedSnssaiList: []models.Snssai{oldA, oldB, demo}},
			{PlmnId: &models.PlmnId{Mcc: "466", Mnc: "92"}, SupportedSnssaiList: []models.Snssai{oldA}},
		},
		NsiList: []nssffactory.NsiConfig{
			{Snssai: snssai(demo)},
			{Snssai: snssai(oldA)},
			{Snssai: snssai(oldB)},
		},
		TaList: []nssffactory.TaConfig{
			{Tai: tai(homePlmn), SupportedSnssaiList: []models.ExtSnssai{ext(oldA), ext(demo), wildcard}},
			{Tai: tai(foreignPlmn), SupportedSnssaiList: []models.ExtSnssai{ext(oldA)},
				RestrictedSnssaiList: []models.Nssf_NSSAIAvail_RestrictedSnssai{{
					HomePlmnId: &models.PlmnId{Mcc: "310", Mnc: "560"},
				}}},
		},
		AmfList: []nssffactory.AmfConfig{{
			NfId: "amf",
			SupportedNssaiAvailabilityData: append(availability(homePlmn, ext(oldB)),
				availability(foreignPlmn, ext(oldB))...),
		}},
		AmfSetList: []nssffactory.AmfSetConfig{{
			AmfSetId:                       "1",
			SupportedNssaiAvailabilityData: availability(homePlmn, ext(oldA), ext(oldB)),
		}},
		MappingListFromPlmn: []nssffactory.MappingFromPlmnConfig{{
			HomePlmnId: &models.PlmnId{Mcc: "310", Mnc: "560"},
			MappingOfSnssai: []models.Nssf_NSSel_MappingOfSnssai{
				{ServingSnssai: snssai(oldA), HomeSnssai: snssai(oldA)},
				{ServingSnssai: snssai(demo), HomeSnssai: snssai(oldB)},
			},
		}},
	}}
}

func applyNSSF(t *testing.T, a adapter.NSSFAdapter, g *global.Global, cfg *nssffactory.Config) *adapter.Recorder {
	t.Helper()
	r := &adapter.Recorder{}
	require.NoError(t, a.Apply(g, cfg, r))
	return r
}

func TestNSSFSliceIdentityMappingChangesNothing(t *testing.T) {
	cfg, want := nssfSample(), nssfSample()
	r := applyNSSF(t, adapter.NSSFAdapter{Anchor: homeA}, &global.Global{Snssais: []models.Snssai{oldA, oldB}}, cfg)
	assert.Empty(t, r.Changes)
	assert.Empty(t, r.NotApplied)
	assert.Equal(t, want, cfg)
}

func TestNSSFSlicesFollowTheAMFAnchor(t *testing.T) {
	cfg := nssfSample()
	r := applyNSSF(t, adapter.NSSFAdapter{Anchor: homeA}, &global.Global{Snssais: []models.Snssai{newA, newB}}, cfg)
	assert.Empty(t, r.NotApplied)

	c := cfg.Configuration
	assert.Equal(t, []models.Snssai{newA, newB, demo}, c.SupportedNssaiInPlmnList[0].SupportedSnssaiList,
		"home supported list mapped, demo slice kept")
	assert.Equal(t, []models.Snssai{oldA}, c.SupportedNssaiInPlmnList[1].SupportedSnssaiList, "other PLMN kept")

	assert.Equal(t, []models.Snssai{demo, newA, newB},
		[]models.Snssai{*c.NsiList[0].Snssai, *c.NsiList[1].Snssai, *c.NsiList[2].Snssai})

	assert.Equal(t, []models.ExtSnssai{ext(newA), ext(demo), {Sst: 1, Sd: "010203", WildcardSd: true}},
		c.TaList[0].SupportedSnssaiList, "home TA mapped; wildcard entries are not plain slices and are kept")
	assert.Equal(t, []models.ExtSnssai{ext(oldA)}, c.TaList[1].SupportedSnssaiList, "foreign TA kept")

	amf := c.AmfList[0].SupportedNssaiAvailabilityData
	assert.Equal(t, []models.ExtSnssai{ext(newB)}, amf[0].SupportedSnssaiList)
	assert.Equal(t, []models.ExtSnssai{ext(oldB)}, amf[1].SupportedSnssaiList, "foreign TAI kept")
	assert.Equal(t, []models.ExtSnssai{ext(newA), ext(newB)},
		c.AmfSetList[0].SupportedNssaiAvailabilityData[0].SupportedSnssaiList)

	m := c.MappingListFromPlmn[0].MappingOfSnssai
	assert.Equal(t, newA, *m[0].ServingSnssai, "serving slice is ours")
	assert.Equal(t, oldA, *m[0].HomeSnssai, "partner's home slice kept")
	assert.Equal(t, demo, *m[1].ServingSnssai)
	assert.Equal(t, oldB, *m[1].HomeSnssai)

	assert.Contains(t, r.Changes, adapter.Change{
		NF: adapter.NSSF, Path: "nsiList[1].snssai.sd", Old: "010203", New: "0000AA",
	})
	assert.Contains(t, r.Changes, adapter.Change{
		NF: adapter.NSSF, Path: "mappingListFromPlmn[0].mappingOfSnssai[0].servingSnssai.sd",
		Old: "010203", New: "0000AA",
	})
}

func TestNSSFSliceMappingRemovesDuplicates(t *testing.T) {
	cfg := nssfSample()
	cfg.Configuration.NsiList = cfg.Configuration.NsiList[1:] // drop the demo NSI so only lists collide
	r := applyNSSF(t, adapter.NSSFAdapter{Anchor: homeA}, &global.Global{Snssais: []models.Snssai{demo, newB}}, cfg)

	c := cfg.Configuration
	assert.Equal(t, []models.Snssai{demo, newB}, c.SupportedNssaiInPlmnList[0].SupportedSnssaiList)
	assert.Equal(t, []models.ExtSnssai{ext(demo), {Sst: 1, Sd: "010203", WildcardSd: true}},
		c.TaList[0].SupportedSnssaiList)
	assert.Contains(t, r.Changes, adapter.Change{
		NF: adapter.NSSF, Path: "supportedNssaiInPlmnList[0].supportedSnssaiList[2]",
		Old: "{2 000001}", New: "<removed duplicate>",
	})
	assert.Contains(t, r.Changes, adapter.Change{
		NF: adapter.NSSF, Path: "taList[0].supportedSnssaiList[1]",
		Old: "{2 000001}", New: "<removed duplicate>",
	})
	assert.Empty(t, r.NotApplied)
}

func TestNSSFSliceMappingRejectsDuplicateNSI(t *testing.T) {
	err := adapter.NSSFAdapter{Anchor: homeA}.Apply(&global.Global{Snssais: []models.Snssai{demo, newB}},
		nssfSample(), &adapter.Recorder{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nsiList[0] and nsiList[1] both describe S-NSSAI {2 000001}")
}

func TestNSSFSliceCountMustMatchTheAnchor(t *testing.T) {
	err := adapter.NSSFAdapter{Anchor: homeA}.Apply(&global.Global{Snssais: []models.Snssai{newA}},
		nssfSample(), &adapter.Recorder{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global snssaiList has 1 entries")
}

func TestNSSFSlicesWithoutAnchorAreNotApplied(t *testing.T) {
	for _, tc := range []struct {
		name   string
		anchor *adapter.SliceAnchor
	}{
		{"no AMF block", nil},
		{"AMF block without slices", &adapter.SliceAnchor{Plmn: &homePlmn}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, want := nssfSample(), nssfSample()
			r := applyNSSF(t, adapter.NSSFAdapter{Anchor: tc.anchor},
				&global.Global{Snssais: []models.Snssai{newA, newB}}, cfg)
			assert.Equal(t, []adapter.NotApplied{{
				NF: adapter.NSSF, Item: "snssaiList",
				Reason:    "NSSF slices are mapped through the AMF block, which is missing",
				Requested: "[{1 0000AA} {3 0000BB}]",
			}}, r.NotApplied, "reported once, without a second missing-slice report")
			assert.Empty(t, r.Changes)
			assert.Equal(t, want, cfg)
		})
	}
}

func TestNSSFReportsAnchorSlicesMissingFromNSSF(t *testing.T) {
	cfg := nssfSample()
	cfg.Configuration.SupportedNssaiInPlmnList[0].SupportedSnssaiList = []models.Snssai{oldA, demo}
	r := applyNSSF(t, adapter.NSSFAdapter{Anchor: homeA}, &global.Global{Snssais: []models.Snssai{newA, newB}}, cfg)
	assert.Equal(t, []adapter.NotApplied{{
		NF: adapter.NSSF, Item: "snssaiList", Reason: "slices are missing from the NSSF home PLMN supported list",
		Requested: "[{3 0000BB}]",
	}}, r.NotApplied)
}

func TestNSSFStandardSlicesNeedNoSupportedEntry(t *testing.T) {
	cfg := nssfSample()
	cfg.Configuration.SupportedNssaiInPlmnList[0].SupportedSnssaiList = []models.Snssai{oldA}
	standard := models.Snssai{Sst: 2}
	r := applyNSSF(t, adapter.NSSFAdapter{Anchor: homeA},
		&global.Global{Snssais: []models.Snssai{newA, standard}}, cfg)
	assert.Empty(t, r.NotApplied, "NSSF accepts SST 1-3 without SD unconfigured")
}

func TestNSSFPlmnReplacesOnlyTheOldHome(t *testing.T) {
	cfg := nssfSample()
	c := cfg.Configuration
	c.SupportedPlmnList = append(c.SupportedPlmnList, foreignPlmn)
	c.AmfSetList[0].SupportedNssaiAvailabilityData[0].TaiList = []models.Tai{*tai(homePlmn), *tai(partnerPlmn)}
	newPlmn := models.PlmnId{Mcc: "001", Mnc: "01"}

	r := applyNSSF(t, adapter.NSSFAdapter{Anchor: homeA},
		&global.Global{Plmn: &newPlmn, Snssais: []models.Snssai{newA, newB}}, cfg)
	assert.Empty(t, r.NotApplied, "the missing-slice check uses the new home PLMN")

	assert.Equal(t, []models.PlmnId{newPlmn, foreignPlmn}, c.SupportedPlmnList)
	assert.Equal(t, newPlmn, *c.SupportedNssaiInPlmnList[0].PlmnId)
	assert.Equal(t, foreignPlmn, *c.SupportedNssaiInPlmnList[1].PlmnId)
	assert.Equal(t, newPlmn, *c.TaList[0].Tai.PlmnId)
	assert.Equal(t, foreignPlmn, *c.TaList[1].Tai.PlmnId)
	assert.Equal(t, partnerPlmn, *c.TaList[1].RestrictedSnssaiList[0].HomePlmnId, "roaming partner kept")
	assert.Equal(t, newPlmn, *c.AmfList[0].SupportedNssaiAvailabilityData[0].Tai.PlmnId)
	assert.Equal(t, foreignPlmn, *c.AmfList[0].SupportedNssaiAvailabilityData[1].Tai.PlmnId)
	set := c.AmfSetList[0].SupportedNssaiAvailabilityData[0]
	assert.Equal(t, newPlmn, *set.Tai.PlmnId)
	assert.Equal(t, newPlmn, *set.TaiList[0].PlmnId)
	assert.Equal(t, partnerPlmn, *set.TaiList[1].PlmnId)
	assert.Equal(t, partnerPlmn, *c.MappingListFromPlmn[0].HomePlmnId, "roaming partner kept")

	assert.Equal(t, []models.ExtSnssai{ext(newA), ext(demo), {Sst: 1, Sd: "010203", WildcardSd: true}},
		c.TaList[0].SupportedSnssaiList, "slices are matched against the old home before the PLMN changes")
}

func TestNSSFPlmnWithoutAnchor(t *testing.T) {
	newPlmn := models.PlmnId{Mcc: "001", Mnc: "01"}
	t.Run("single supported PLMN is the home", func(t *testing.T) {
		cfg := nssfSample()
		r := applyNSSF(t, adapter.NSSFAdapter{}, &global.Global{Plmn: &newPlmn}, cfg)
		assert.Empty(t, r.NotApplied)
		assert.Equal(t, []models.PlmnId{newPlmn}, cfg.Configuration.SupportedPlmnList)
		assert.Equal(t, foreignPlmn, *cfg.Configuration.SupportedNssaiInPlmnList[1].PlmnId)
	})
	t.Run("several supported PLMNs are ambiguous", func(t *testing.T) {
		cfg := nssfSample()
		cfg.Configuration.SupportedPlmnList = append(cfg.Configuration.SupportedPlmnList, foreignPlmn)
		want := nssfSample()
		want.Configuration.SupportedPlmnList = append(want.Configuration.SupportedPlmnList, foreignPlmn)
		r := applyNSSF(t, adapter.NSSFAdapter{}, &global.Global{Plmn: &newPlmn}, cfg)
		assert.Equal(t, []adapter.NotApplied{{
			NF: adapter.NSSF, Item: "plmn", Reason: "NSSF home PLMN is ambiguous without an AMF block",
			Requested: "{001 01}",
		}}, r.NotApplied)
		assert.Equal(t, want, cfg)
	})
}

func TestAMFSliceAnchor(t *testing.T) {
	assert.Nil(t, adapter.AMFSliceAnchor(nil))
	assert.Nil(t, adapter.AMFSliceAnchor(&amffactory.Config{}))

	amf := &amffactory.Config{Configuration: &amffactory.Configuration{
		PlmnSupportList: []amffactory.PlmnSupportItem{
			{PlmnId: &models.PlmnId{Mcc: "208", Mnc: "93"}, SNssaiList: []models.Snssai{oldA, oldB}},
			{PlmnId: &models.PlmnId{Mcc: "466", Mnc: "92"}, SNssaiList: []models.Snssai{oldB, demo}},
		},
	}}
	a := adapter.AMFSliceAnchor(amf)
	require.NotNil(t, a)
	assert.Equal(t, homePlmn, *a.Plmn)
	assert.Equal(t, []models.Snssai{oldA, oldB, demo}, a.Snssais, "distinct, in path order like AMF's mapping")

	amf.Configuration.PlmnSupportList[0].PlmnId.Mcc = "001"
	amf.Configuration.PlmnSupportList[0].SNssaiList[0] = newA
	assert.Equal(t, homePlmn, *a.Plmn, "anchor is a copy taken before AMF is rewritten")
	assert.Equal(t, oldA, a.Snssais[0])
}

// TestNSSFValidateSample: the sample nssf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestNSSFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "nssf").NSSF
	require.NoError(t, adapter.NSSFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.NrfUri = "not a url"
	err := adapter.NSSFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must be an absolute URL")
}
