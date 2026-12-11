package adapter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	webuifactory "github.com/free5gc/webconsole/backend/factory"
)

func webuiSample() *webuifactory.Config {
	return &webuifactory.Config{
		Info: &webuifactory.Info{Version: "1.0.3"},
		Configuration: &webuifactory.Configuration{
			Mongodb:   &webuifactory.Mongodb{Name: "free5gc", Url: "mongodb://localhost:27017"},
			NrfUri:    "http://127.0.0.10:8000",
			WebServer: &webuifactory.WebServer{Scheme: "http", IP: "0.0.0.0", PORT: "5000"},
			BillingServer: &webuifactory.BillingServer{
				Enable: true, HostIPv4: "127.0.0.1", ListenPort: 2121,
				PortRange: webuifactory.PortRange{Start: 2123, End: 2130}, BastPath: "/tmp/webconsole",
			},
		},
		Logger: &webuifactory.Logger{Enable: true, Level: "info"},
	}
}

func TestWebUIApplyCommonFields(t *testing.T) {
	cfg := webuiSample()
	enable, level, caller := false, "debug", true
	idle := 30 * time.Second
	r := &adapter.Recorder{}
	require.NoError(t, adapter.WebUIAdapter{}.Apply(&global.Global{
		Nrf:       &global.NrfRef{Scheme: "https", Host: "nrf", Port: 443},
		MongoDB:   &global.MongoDB{Name: ptr("db2"), Url: ptr("mongodb://db:27017")},
		Logger:    &global.Logger{Enable: &enable, Level: &level, ReportCaller: &caller},
		SbiScheme: ptr("https"),
		Timeouts:  &global.Timeouts{Idle: &idle},
	}, cfg, r))

	c := cfg.Configuration
	assert.Equal(t, "https://nrf:443", c.NrfUri)
	assert.Equal(t, webuifactory.Mongodb{Name: "db2", Url: "mongodb://db:27017"}, *c.Mongodb)
	assert.Equal(t, webuifactory.Logger{Enable: false, Level: "debug", ReportCaller: true}, *cfg.Logger)
	assert.Equal(t, "http", c.WebServer.Scheme, "the browser-facing server is not an SBI")
	assert.Equal(t, []adapter.Change{
		{NF: adapter.WEBUI, Path: "logger.enable", Old: "true", New: "false"},
		{NF: adapter.WEBUI, Path: "logger.level", Old: "info", New: "debug"},
		{NF: adapter.WEBUI, Path: "logger.reportCaller", Old: "false", New: "true"},
		{NF: adapter.WEBUI, Path: "nrfUri", Old: "http://127.0.0.10:8000", New: "https://nrf:443"},
		{NF: adapter.WEBUI, Path: "mongodb.name", Old: "free5gc", New: "db2"},
		{NF: adapter.WEBUI, Path: "mongodb.url", Old: "mongodb://localhost:27017", New: "mongodb://db:27017"},
	}, r.Changes, "exactly these paths; sbiScheme and timeouts have no WebUI field")
}

func TestWebUIApplyCreatesMissingBlocksOnlyWhenGiven(t *testing.T) {
	level := "warn"
	cfg := webuiSample()
	cfg.Configuration.Mongodb, cfg.Logger = nil, nil
	require.NoError(t, adapter.WebUIAdapter{}.Apply(&global.Global{}, cfg, &adapter.Recorder{}))
	assert.Nil(t, cfg.Configuration.Mongodb)
	assert.Nil(t, cfg.Logger)

	require.NoError(t, adapter.WebUIAdapter{}.Apply(&global.Global{
		MongoDB: &global.MongoDB{Url: ptr("mongodb://db:27017")},
		Logger:  &global.Logger{Level: &level},
	}, cfg, &adapter.Recorder{}))
	assert.Equal(t, webuifactory.Mongodb{Url: "mongodb://db:27017"}, *cfg.Configuration.Mongodb)
	assert.Equal(t, "warn", cfg.Logger.Level)
}

func TestWebUIValidate(t *testing.T) {
	require.NoError(t, adapter.WebUIAdapter{}.Validate(webuiSample()))
	for _, tc := range []struct {
		name    string
		mutate  func(*webuifactory.Config)
		wantErr string
	}{
		{"relative nrfUri", func(c *webuifactory.Config) { c.Configuration.NrfUri = "127.0.0.10:8000" },
			`configuration.nrfUri "127.0.0.10:8000" must be an absolute URL`},
		{"bad mongodb url", func(c *webuifactory.Config) { c.Configuration.Mongodb.Url = "http://db" },
			`configuration.mongodb.url "http://db" must start with mongodb://`},
		{"webconsole's own checks", func(c *webuifactory.Config) { c.Logger.Level = "loud" }, "Logger.Level"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := webuiSample()
			tc.mutate(cfg)
			err := adapter.WebUIAdapter{}.Validate(cfg)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// TestWebUIValidateSample: the sample webui block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestWebUIValidateSample(t *testing.T) {
	cfg := sampleInput(t, "webui").WebUI
	require.NoError(t, adapter.WebUIAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.NrfUri = "127.0.0.10:8000"
	err := adapter.WebUIAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must be an absolute URL")
}
