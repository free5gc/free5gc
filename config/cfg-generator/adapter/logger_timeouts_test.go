package adapter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	n3iwffactory "github.com/free5gc/n3iwf/pkg/factory"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	tngffactory "github.com/free5gc/tngf/pkg/factory"
)

// TestLoggerAndTimeoutsOnNonCommonShapes covers the adapters that sbiCases
// does not: NSSF, and N3IWF and TNGF, which only have idleTimeout. Each runs
// with and without a logger block in the NF config.
func TestLoggerAndTimeoutsOnNonCommonShapes(t *testing.T) {
	g := &global.Global{
		Logger:   &global.Logger{Enable: ptr(true), Level: ptr("debug"), ReportCaller: ptr(true)},
		Timeouts: &global.Timeouts{Idle: ptr(30 * time.Second), ReadIdle: ptr(time.Minute), Ping: ptr(15 * time.Second)},
	}
	logger := map[string]string{"logger.enable": "true", "logger.level": "debug", "logger.reportCaller": "true"}
	cases := []struct {
		nf    adapter.NFName
		apply func(withLogger bool, r *adapter.Recorder) error
		extra map[string]string
	}{
		{
			nf: adapter.NSSF,
			apply: func(withLogger bool, r *adapter.Recorder) error {
				cfg := &nssffactory.Config{Configuration: &nssffactory.Configuration{}}
				if withLogger {
					cfg.Logger = &nssffactory.Logger{Level: "info"}
				}
				return adapter.NSSFAdapter{}.Apply(g, cfg, r)
			},
			extra: map[string]string{"idleTimeout": "30s", "readIdleTimeout": "1m0s", "pingTimeout": "15s"},
		},
		{
			nf: adapter.N3IWF,
			apply: func(withLogger bool, r *adapter.Recorder) error {
				cfg := newN3IWFConfig()
				if withLogger {
					cfg.Logger = &n3iwffactory.Logger{Level: "info"}
				}
				return adapter.N3IWFAdapter{}.Apply(g, cfg, r)
			},
			extra: map[string]string{"idleTimeout": "30s"},
		},
		{
			nf: adapter.TNGF,
			apply: func(withLogger bool, r *adapter.Recorder) error {
				cfg := newTNGFConfig("1")
				if withLogger {
					cfg.Logger = &tngffactory.Logger{Level: "info"}
				}
				return adapter.TNGFAdapter{}.Apply(g, cfg, r)
			},
			extra: map[string]string{"idleTimeout": "30s"},
		},
	}
	for _, tc := range cases {
		t.Run(string(tc.nf), func(t *testing.T) {
			for _, withLogger := range []bool{true, false} {
				r := &adapter.Recorder{}
				require.NoError(t, tc.apply(withLogger, r))
				got := map[string]string{}
				for _, c := range r.Changes {
					got[c.Path] = c.New
				}
				want := map[string]string{}
				for k, v := range logger {
					want[k] = v
				}
				for k, v := range tc.extra {
					want[k] = v
				}
				assert.Equal(t, want, got, "withLogger=%v", withLogger)
			}
		})
	}
}
