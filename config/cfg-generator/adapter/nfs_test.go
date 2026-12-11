package adapter_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ausffactory "github.com/free5gc/ausf/pkg/factory"
	bsffactory "github.com/free5gc/bsf/pkg/factory"
	chffactory "github.com/free5gc/chf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/generator"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/config/cfg-generator/internal/testfixture"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	n3iwffactory "github.com/free5gc/n3iwf/pkg/factory"
	neffactory "github.com/free5gc/nef/pkg/factory"
	nrffactory "github.com/free5gc/nrf/pkg/factory"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	"github.com/free5gc/openapi/models"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	scpfactory "github.com/free5gc/scp/pkg/factory"
	tngffactory "github.com/free5gc/tngf/pkg/factory"
	udmfactory "github.com/free5gc/udm/pkg/factory"
	udrfactory "github.com/free5gc/udr/pkg/factory"
	webuifactory "github.com/free5gc/webconsole/backend/factory"
)

func TestAdapterMetadata(t *testing.T) {
	cases := []struct {
		nf, file string
		gotNF    adapter.NFName
		gotFile  string
	}{
		{"ausf", "ausfcfg.yaml", adapter.AUSFAdapter{}.NF(), adapter.AUSFAdapter{}.FileName()},
		{"bsf", "bsfcfg.yaml", adapter.BSFAdapter{}.NF(), adapter.BSFAdapter{}.FileName()},
		{"chf", "chfcfg.yaml", adapter.CHFAdapter{}.NF(), adapter.CHFAdapter{}.FileName()},
		{"n3iwf", "n3iwfcfg.yaml", adapter.N3IWFAdapter{}.NF(), adapter.N3IWFAdapter{}.FileName()},
		{"nef", "nefcfg.yaml", adapter.NEFAdapter{}.NF(), adapter.NEFAdapter{}.FileName()},
		{"nrf", "nrfcfg.yaml", adapter.NRFAdapter{}.NF(), adapter.NRFAdapter{}.FileName()},
		{"nssf", "nssfcfg.yaml", adapter.NSSFAdapter{}.NF(), adapter.NSSFAdapter{}.FileName()},
		{"pcf", "pcfcfg.yaml", adapter.PCFAdapter{}.NF(), adapter.PCFAdapter{}.FileName()},
		{"scp", "scpcfg.yaml", adapter.SCPAdapter{}.NF(), adapter.SCPAdapter{}.FileName()},
		{"tngf", "tngfcfg.yaml", adapter.TNGFAdapter{}.NF(), adapter.TNGFAdapter{}.FileName()},
		{"udm", "udmcfg.yaml", adapter.UDMAdapter{}.NF(), adapter.UDMAdapter{}.FileName()},
		{"udr", "udrcfg.yaml", adapter.UDRAdapter{}.NF(), adapter.UDRAdapter{}.FileName()},
		{"upf", "upfcfg.yaml", adapter.UPFAdapter{}.NF(), adapter.UPFAdapter{}.FileName()},
		{"webui", "webuicfg.yaml", adapter.WebUIAdapter{}.NF(), adapter.WebUIAdapter{}.FileName()},
	}
	for _, tc := range cases {
		assert.Equal(t, adapter.NFName(tc.nf), tc.gotNF)
		assert.Equal(t, tc.file, tc.gotFile)
	}
}

// TestAdaptersNilGlobalAndMissingConfiguration covers the two guard clauses
// every wrapped NF adapter shares.
func TestAdaptersNilGlobalAndMissingConfiguration(t *testing.T) {
	g := &global.Global{Plmn: &models.PlmnId{Mcc: "001", Mnc: "01"}}
	cases := map[string]func(*global.Global, *adapter.Recorder) error{
		"ausf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.AUSFAdapter{}.Apply(g, &ausffactory.Config{}, r)
		},
		"bsf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.BSFAdapter{}.Apply(g, &bsffactory.Config{}, r)
		},
		"chf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.CHFAdapter{}.Apply(g, &chffactory.Config{}, r)
		},
		"n3iwf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.N3IWFAdapter{}.Apply(g, &n3iwffactory.Config{}, r)
		},
		"nef": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.NEFAdapter{}.Apply(g, &neffactory.Config{}, r)
		},
		"nrf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.NRFAdapter{}.Apply(g, &nrffactory.Config{}, r)
		},
		"nssf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.NSSFAdapter{}.Apply(g, &nssffactory.Config{}, r)
		},
		"pcf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.PCFAdapter{}.Apply(g, &pcffactory.Config{}, r)
		},
		"scp": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.SCPAdapter{}.Apply(g, &scpfactory.Config{}, r)
		},
		"tngf": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.TNGFAdapter{}.Apply(g, &tngffactory.Config{}, r)
		},
		"udm": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.UDMAdapter{}.Apply(g, &udmfactory.Config{}, r)
		},
		"udr": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.UDRAdapter{}.Apply(g, &udrfactory.Config{}, r)
		},
		"webui": func(g *global.Global, r *adapter.Recorder) error {
			return adapter.WebUIAdapter{}.Apply(g, &webuifactory.Config{}, r)
		},
	}
	for nf, apply := range cases {
		t.Run(nf, func(t *testing.T) {
			r := &adapter.Recorder{}
			assert.NoError(t, apply(nil, r), "nil global is a no-op")
			err := apply(g, r)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "configuration block is missing")
			assert.Empty(t, r.Changes)
		})
	}
	assert.NoError(t, adapter.UPFAdapter{}.Apply(nil, &upffactory.Config{}, &adapter.Recorder{}))
}

func TestMongoBlockCreatedOnlyWhenGiven(t *testing.T) {
	g := &global.Global{MongoDB: &global.MongoDB{Url: ptr("mongodb://db:27017")}}

	pcf := &pcffactory.Config{Configuration: &pcffactory.Configuration{}}
	r := &adapter.Recorder{}
	require.NoError(t, adapter.PCFAdapter{}.Apply(g, pcf, r))
	require.NotNil(t, pcf.Configuration.Mongodb)
	assert.Equal(t, "mongodb://db:27017", pcf.Configuration.Mongodb.Url)
	assert.Equal(t, []adapter.Change{{NF: adapter.PCF, Path: "mongodb.url", Old: "", New: "mongodb://db:27017"}}, r.Changes)

	udr := &udrfactory.Config{Configuration: &udrfactory.Configuration{}}
	require.NoError(t, adapter.UDRAdapter{}.Apply(&global.Global{Tac: ptr("000001")}, udr, &adapter.Recorder{}))
	assert.Nil(t, udr.Configuration.Mongodb, "not created without global mongodb")

	chf := &chffactory.Config{Configuration: &chffactory.Configuration{}}
	require.NoError(t, adapter.CHFAdapter{}.Apply(g, chf, &adapter.Recorder{}))
	assert.Equal(t, "mongodb://db:27017", chf.Configuration.Mongodb.Url)

	bsf := &bsffactory.Config{Configuration: &bsffactory.Configuration{}}
	require.NoError(t, adapter.BSFAdapter{}.Apply(g, bsf, &adapter.Recorder{}))
	assert.Equal(t, "mongodb://db:27017", bsf.Configuration.MongoDB.Url)
}

// sampleInput loads the nf block of config/global-config.yaml the way the
// generator does.
func sampleInput(t *testing.T, nf string) *generator.Input {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.yaml")
	require.NoError(t, os.WriteFile(path, []byte(testfixture.NFBlocks(t, nf)), 0o600))
	in, err := generator.Load(path)
	require.NoError(t, err)
	return in
}
