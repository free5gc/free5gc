package generator_test

import (
	"path/filepath"
	"strings"
	"testing"

	bsffactory "github.com/free5gc/bsf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/generator"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	"github.com/free5gc/openapi/models"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegrationRegistrationSettingsReachNFLoaders(t *testing.T) {
	out := t.TempDir()
	res, err := generator.Run(generator.Options{
		InputPath: writeAllInput(t, `global:
  plmn: {mcc: "001", mnc: "01"}
  dnnList: [ims]`),
		OutDir: out, Strict: true,
	})
	require.NoError(t, err)
	assert.Empty(t, res.NotApplied)
	pcf, err := pcffactory.ReadConfig(filepath.Join(out, "pcfcfg.yaml"))
	require.NoError(t, err)
	assert.Equal(t, []string{"free5gc", "ims"}, pcf.GetDnnList())
	bsf, err := bsffactory.ReadConfig(filepath.Join(out, "bsfcfg.yaml"))
	require.NoError(t, err)
	assert.Equal(t, []models.PlmnId{{Mcc: "001", Mnc: "01"}}, bsf.GetPlmnList())
}

// TestIntegrationSliceOverrideReachesNSSF changes the slices and the PLMN together and
// checks, through the NF loaders, that AMF, SMF and NSSF agree on them.
func TestIntegrationSliceOverrideReachesNSSF(t *testing.T) {
	input := writeAllInput(t, `global:
  plmn: {mcc: "001", mnc: "01"}
  snssaiList:
    - {sst: 3, sd: "222222"}
    - {sst: 4, sd: "333333"}`)
	out := t.TempDir()
	res, err := generator.Run(generator.Options{InputPath: input, OutDir: out, Strict: true})
	require.NoError(t, err, "every slice is applied, so strict mode succeeds")
	assert.Empty(t, res.NotApplied)
	requireAcceptedByNFs(t, out)

	want := []models.Snssai{{Sst: 3, Sd: "222222"}, {Sst: 4, Sd: "333333"}}
	plmn := models.PlmnId{Mcc: "001", Mnc: "01"}
	got := decodeAll(t, out)
	assert.Equal(t, want, got.AMF.Configuration.PlmnSupportList[0].SNssaiList)
	assert.Equal(t, want, []models.Snssai{
		*got.SMF.Configuration.SNssaiInfo[0].SNssai, *got.SMF.Configuration.SNssaiInfo[1].SNssai,
	})

	nssf, err := nssffactory.ReadConfig(filepath.Join(out, "nssfcfg.yaml"))
	require.NoError(t, err)
	c := nssf.Configuration
	require.Equal(t, plmn, *c.SupportedNssaiInPlmnList[0].PlmnId)
	home := c.SupportedNssaiInPlmnList[0].SupportedSnssaiList
	var nsis []models.Snssai
	for _, nsi := range c.NsiList {
		nsis = append(nsis, *nsi.Snssai)
	}
	for _, s := range want {
		assert.Contains(t, home, s, "NSSF accepts the slice in the home PLMN")
		assert.Contains(t, nsis, s, "NSSF finds an NSI for the slice")
	}
	for _, old := range []models.Snssai{{Sst: 1, Sd: "010203"}, {Sst: 1, Sd: "112233"}} {
		assert.NotContains(t, home, old)
		assert.NotContains(t, nsis, old)
	}

	original, err := generator.Load(input)
	require.NoError(t, err)
	assert.Equal(t, original.NSSF.Configuration.TaList, c.TaList, "foreign TAs are kept")
	assert.Equal(t, original.NSSF.Configuration.MappingListFromPlmn, c.MappingListFromPlmn,
		"the sample roaming mappings do not use the deployment's slices")
}

// TestIntegrationSliceOverrideDeduplicatesNSSFSupportedList maps a slice onto a demo
// slice that NSSF already lists but that has no NSI of its own.
func TestIntegrationSliceOverrideDeduplicatesNSSFSupportedList(t *testing.T) {
	input := writeAllInput(t, `global:
  snssaiList:
    - {sst: 2, sd: "000002"}
    - {sst: 1, sd: "112233"}`)
	out := t.TempDir()
	res, err := generator.Run(generator.Options{InputPath: input, OutDir: out, Strict: true})
	require.NoError(t, err)
	assert.Contains(t, res.Changes, adapter.Change{
		NF: adapter.NSSF, Path: "supportedNssaiInPlmnList[0].supportedSnssaiList[4]",
		Old: "{2 000002}", New: "<removed duplicate>",
	})
	nssf, err := nssffactory.ReadConfig(filepath.Join(out, "nssfcfg.yaml"))
	require.NoError(t, err)
	home := nssf.Configuration.SupportedNssaiInPlmnList[0].SupportedSnssaiList
	assert.Equal(t, []models.Snssai{
		{Sst: 2, Sd: "000002"}, {Sst: 1, Sd: "112233"}, {Sst: 1, Sd: "000003"}, {Sst: 2, Sd: "000001"},
	}, home)
}

func TestIntegrationMongoCredentialsDoNotReachChangeLog(t *testing.T) {
	input := writeAllInput(t, `global:
  mongodb:
    url: mongodb://audit_user:synthetic_password@127.0.0.1:27017`)
	res, err := generator.Run(generator.Options{InputPath: input, OutDir: t.TempDir(), DryRun: true})
	require.NoError(t, err)
	var log strings.Builder
	for _, change := range res.Changes {
		log.WriteString(change.String())
	}
	assert.NotContains(t, log.String(), "audit_user")
	assert.NotContains(t, log.String(), "synthetic_password")
	assert.Contains(t, log.String(), "mongodb://127.0.0.1:27017")
}
