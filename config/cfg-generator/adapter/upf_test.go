package adapter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

func newUPFConfig() *upffactory.Config {
	return &upffactory.Config{
		Version: "1.0.3",
		Pfcp:    &upffactory.Pfcp{Addr: "127.0.0.8", NodeID: "127.0.0.8", RetransTimeout: time.Second},
		Gtpu:    &upffactory.Gtpu{Forwarder: "gtp5g"},
		DnnList: []upffactory.DnnList{
			{Dnn: "internet", Cidr: "10.60.0.0/16"},
			{Dnn: "internet", Cidr: "10.61.0.0/16"},
		},
		Logger: &upffactory.Logger{Level: "info"},
	}
}

func TestUPFApply(t *testing.T) {
	cfg := newUPFConfig()
	r := &adapter.Recorder{}
	require.NoError(t, adapter.UPFAdapter{}.Apply(&global.Global{
		Dnns:     []string{"ims"},
		Logger:   &global.Logger{Level: ptr("debug")},
		Timeouts: &global.Timeouts{Idle: ptr(time.Second)}, // UPF has none: ignored
		Plmn:     &models.PlmnId{Mcc: "001", Mnc: "01"},    // UPF has none: ignored
	}, cfg, r))
	assert.Equal(t, []adapter.Change{
		{NF: adapter.UPF, Path: "dnnList[0].dnn", Old: "internet", New: "ims"},
		{NF: adapter.UPF, Path: "dnnList[1].dnn", Old: "internet", New: "ims"},
		{NF: adapter.UPF, Path: "logger.level", Old: "info", New: "debug"},
	}, r.Changes)

	r = &adapter.Recorder{}
	err := adapter.UPFAdapter{}.Apply(&global.Global{Dnns: []string{"a", "b"}}, newUPFConfig(), r)
	require.Error(t, err)
	assert.Empty(t, r.Changes)

	nolog := newUPFConfig()
	nolog.Logger = nil
	require.NoError(t, adapter.UPFAdapter{}.Apply(&global.Global{Logger: &global.Logger{Level: ptr("warn")}}, nolog, &adapter.Recorder{}))
	assert.Equal(t, "warn", nolog.Logger.Level)
}

func TestUPFValidate(t *testing.T) {
	require.NoError(t, adapter.UPFAdapter{}.Validate(newUPFConfig()))

	bad := newUPFConfig()
	bad.DnnList[0].Cidr = "10.60.0.0"
	assert.Error(t, adapter.UPFAdapter{}.Validate(bad), "cidr tag must be enforced")

	badVersion := newUPFConfig()
	badVersion.Version = "9.9.9"
	assert.Error(t, adapter.UPFAdapter{}.Validate(badVersion))
}

// TestUPFValidateSample: the sample upf block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestUPFValidateSample(t *testing.T) {
	cfg := sampleInput(t, "upf").UPF
	require.NoError(t, adapter.UPFAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.DnnList[0].Cidr = "10.60.0.0"
	err := adapter.UPFAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not validate as cidr")
}
