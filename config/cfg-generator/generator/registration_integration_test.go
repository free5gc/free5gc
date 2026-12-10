package generator_test

import (
	"path/filepath"
	"strings"
	"testing"

	bsffactory "github.com/free5gc/bsf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/generator"
	"github.com/free5gc/openapi/models"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistrationSettingsReachNFLoaders(t *testing.T) {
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
	assert.Equal(t, []string{"ims"}, pcf.GetDnnList())
	bsf, err := bsffactory.ReadConfig(filepath.Join(out, "bsfcfg.yaml"))
	require.NoError(t, err)
	assert.Equal(t, []models.PlmnId{{Mcc: "001", Mnc: "01"}}, bsf.GetPlmnList())
}

func TestSliceOverrideReportsNSSFGap(t *testing.T) {
	input := writeAllInput(t, `global:
  snssaiList:
    - {sst: 3, sd: "222222"}
    - {sst: 4, sd: "333333"}`)
	out := t.TempDir()
	before := snapshot(t, out)
	res, err := generator.Run(generator.Options{InputPath: input, OutDir: out, Strict: true})
	require.Error(t, err)
	assert.Equal(t, 6, generator.ExitCode(err))
	assert.Equal(t, before, snapshot(t, out), "strict failure must write no configs")
	require.Len(t, res.NotApplied, 1)
	assert.Equal(t, adapter.NSSF, res.NotApplied[0].NF)
	assert.Equal(t, "snssaiList", res.NotApplied[0].Item)

	original, err := generator.Load(input)
	require.NoError(t, err)
	_, err = generator.Run(generator.Options{InputPath: input, OutDir: out})
	require.NoError(t, err)
	actual := decodeAll(t, out)
	assert.Equal(t, original.NSSF.Configuration.SupportedNssaiInPlmnList,
		actual.NSSF.Configuration.SupportedNssaiInPlmnList, "NSSF references are not guessed")
	assert.Equal(t, []models.Snssai{{Sst: 3, Sd: "222222"}, {Sst: 4, Sd: "333333"}},
		actual.AMF.Configuration.PlmnSupportList[0].SNssaiList)
}

func TestMongoCredentialsDoNotReachChangeLog(t *testing.T) {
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
