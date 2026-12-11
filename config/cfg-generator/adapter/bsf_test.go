package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bsffactory "github.com/free5gc/bsf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/openapi/models"
)

func TestBSFRegistrationPlmns(t *testing.T) {
	for _, plmn := range []*models.PlmnId{nil, {Mcc: "208", Mnc: "93"}, {Mcc: "001", Mnc: "01"}} {
		original := []models.PlmnId{{Mcc: "999", Mnc: "99"}}
		cfg := &bsffactory.Config{Configuration: &bsffactory.Configuration{PlmnList: original}}
		r := &adapter.Recorder{}
		require.NoError(t, adapter.BSFAdapter{}.Apply(&global.Global{Plmn: plmn}, cfg, r))
		assert.Empty(t, r.NotApplied)
		if plmn == nil {
			assert.Equal(t, original, cfg.GetPlmnList())
			assert.Empty(t, r.Changes)
		} else {
			assert.Equal(t, []models.PlmnId{*plmn}, cfg.GetPlmnList())
			assert.Len(t, r.Changes, 1)
			plmn.Mcc = "mutated"
			assert.NotEqual(t, plmn.Mcc, cfg.Configuration.PlmnList[0].Mcc)
		}
	}
}

func validBSF() *bsffactory.Config {
	return &bsffactory.Config{
		Info: &bsffactory.Info{Version: "1.0.0"},
		Configuration: &bsffactory.Configuration{
			Sbi:     &bsffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.15", BindingIPv4: "127.0.0.15", Port: 8000},
			NrfUri:  "http://127.0.0.10:8000",
			MongoDB: &bsffactory.MongoDB{Name: "free5gc", Url: "mongodb://127.0.0.1:27017"},
		},
		Logger: &bsffactory.Logger{Level: "info"},
	}
}

func TestBSFValidate(t *testing.T) {
	require.NoError(t, adapter.BSFAdapter{}.Validate(validBSF()))

	cases := []struct {
		name    string
		mutate  func(*bsffactory.Config)
		wantErr string
	}{
		{"wrong version", func(c *bsffactory.Config) { c.Info.Version = "1.0.9" }, `info.version must be "1.0.0"`},
		{"no info", func(c *bsffactory.Config) { c.Info = nil }, "info.version"},
		{"no logger", func(c *bsffactory.Config) { c.Logger = nil }, "logger is required"},
		{"bad level", func(c *bsffactory.Config) { c.Logger.Level = "loud" }, `logger.level "loud" is invalid`},
		{"no configuration", func(c *bsffactory.Config) { c.Configuration = nil }, "configuration is required"},
		{"no sbi", func(c *bsffactory.Config) { c.Configuration.Sbi = nil }, "configuration.sbi is required"},
		{"bad scheme", func(c *bsffactory.Config) { c.Configuration.Sbi.Scheme = "ftp" }, "must be http or https"},
		{"no register ip", func(c *bsffactory.Config) { c.Configuration.Sbi.RegisterIPv4 = "" }, "registerIPv4 or registerIPv6"},
		{"no binding ip", func(c *bsffactory.Config) { c.Configuration.Sbi.BindingIPv4 = "" }, "bindingIPv4 or bindingIPv6"},
		{"bad port", func(c *bsffactory.Config) { c.Configuration.Sbi.Port = 70000 }, "port 70000"},
		{"bad nrfUri", func(c *bsffactory.Config) { c.Configuration.NrfUri = "127.0.0.10" }, "nrfUri"},
		{"no mongodb", func(c *bsffactory.Config) { c.Configuration.MongoDB = nil }, "mongodb.name and url are required"},
		{"bad mongodb url", func(c *bsffactory.Config) { c.Configuration.MongoDB.Url = "http://db" }, "must start with mongodb://"},
		{"empty PLMN list", func(c *bsffactory.Config) { c.Configuration.PlmnList = []models.PlmnId{} }, "plmnList must not be empty"},
		{"invalid PLMN", func(c *bsffactory.Config) {
			c.Configuration.PlmnList = []models.PlmnId{{Mcc: "1", Mnc: "01"}}
		}, "configuration.plmnList[0]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validBSF()
			tc.mutate(cfg)
			err := adapter.BSFAdapter{}.Validate(cfg)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// TestBSFValidateSample: the sample bsf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestBSFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "bsf").BSF
	require.NoError(t, adapter.BSFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.MongoDB.Url = "http://db"
	err := adapter.BSFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must start with mongodb://")
}
