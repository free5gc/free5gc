package adapter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	nrffactory "github.com/free5gc/nrf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

func newNRFConfig() *nrffactory.Config {
	return &nrffactory.Config{
		Configuration: &nrffactory.Configuration{
			Sbi:           &nrffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.10", Port: 8000},
			MongoDB:       &nrffactory.MongoDB{Name: "free5gc", Url: "mongodb://127.0.0.1:27017"},
			DefaultPlmnId: models.PlmnId{Mcc: "208", Mnc: "93"},
		},
		Logger: &nrffactory.Logger{Level: "info"},
	}
}

func TestNRFConsistencyCheck(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*nrffactory.Config)
		g       *global.Global
		wantErr string
	}{
		{name: "matches", g: &global.Global{Nrf: &global.NrfRef{Scheme: "http", Host: "127.0.0.10", Port: 8000}}},
		{
			name:   "port 0 means the NRF default 8000",
			mutate: func(c *nrffactory.Config) { c.Configuration.Sbi.Port = 0 },
			g:      &global.Global{Nrf: &global.NrfRef{Scheme: "http", Host: "127.0.0.10", Port: 8000}},
		},
		{
			name: "sbiScheme switches the effective NRF scheme",
			g: &global.Global{
				SbiScheme: ptr("https"),
				Nrf:       &global.NrfRef{Scheme: "https", Host: "127.0.0.10", Port: 8000},
			},
		},
		{
			name:    "host differs",
			g:       &global.Global{Nrf: &global.NrfRef{Scheme: "http", Host: "10.0.0.1", Port: 8000}},
			wantErr: "global nrf http://10.0.0.1:8000 does not match the NRF's own SBI http://127.0.0.10:8000",
		},
		{
			name:    "port differs",
			g:       &global.Global{Nrf: &global.NrfRef{Scheme: "http", Host: "127.0.0.10", Port: 9000}},
			wantErr: "does not match",
		},
		{
			name:    "scheme differs",
			g:       &global.Global{Nrf: &global.NrfRef{Scheme: "https", Host: "127.0.0.10", Port: 8000}},
			wantErr: "https://127.0.0.10:8000 does not match the NRF's own SBI http://127.0.0.10:8000",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newNRFConfig()
			if tc.mutate != nil {
				tc.mutate(cfg)
			}
			g := tc.g
			g.Plmn = &models.PlmnId{Mcc: "001", Mnc: "01"} // would change if applied
			r := &adapter.Recorder{}
			err := adapter.NRFAdapter{}.Apply(g, cfg, r)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
			assert.Empty(t, r.Changes, "checked before any change")
		})
	}
}

func TestNRFApplyFields(t *testing.T) {
	cfg := newNRFConfig()
	r := &adapter.Recorder{}
	require.NoError(t, adapter.NRFAdapter{}.Apply(&global.Global{
		Plmn:     &models.PlmnId{Mcc: "001", Mnc: "01"},
		MongoDB:  &global.MongoDB{Name: ptr("db2"), Url: ptr("mongodb://db:27017")},
		Logger:   &global.Logger{Level: ptr("warn")},
		Timeouts: &global.Timeouts{Ping: ptr(5 * time.Second)},
	}, cfg, r))

	assert.Equal(t, []adapter.Change{
		{NF: adapter.NRF, Path: "DefaultPlmnId.mcc", Old: "208", New: "001"},
		{NF: adapter.NRF, Path: "DefaultPlmnId.mnc", Old: "93", New: "01"},
		{NF: adapter.NRF, Path: "logger.level", Old: "info", New: "warn"},
		{NF: adapter.NRF, Path: "pingTimeout", Old: "<unset>", New: "5s"},
		{NF: adapter.NRF, Path: "mongodb.name", Old: "free5gc", New: "db2"},
		{NF: adapter.NRF, Path: "mongodb.url", Old: "mongodb://127.0.0.1:27017", New: "mongodb://db:27017"},
	}, r.Changes)
}

// TestNRFValidateSample: the sample nrf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestNRFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "nrf").NRF
	require.NoError(t, adapter.NRFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.Sbi.Port = 70000
	err := adapter.NRFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid Port")
}
