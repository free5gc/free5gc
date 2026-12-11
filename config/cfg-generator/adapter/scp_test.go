package adapter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	amffactory "github.com/free5gc/amf/pkg/factory"
	ausffactory "github.com/free5gc/ausf/pkg/factory"
	chffactory "github.com/free5gc/chf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	neffactory "github.com/free5gc/nef/pkg/factory"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	scpfactory "github.com/free5gc/scp/pkg/factory"
	smffactory "github.com/free5gc/smf/pkg/factory"
	udmfactory "github.com/free5gc/udm/pkg/factory"
	udrfactory "github.com/free5gc/udr/pkg/factory"
)

// scpSources returns every source NF with a distinct SBI address
// 127.0.0.<n>:8000 (scheme http), and a UPF with an EES at 127.0.0.8:8088.
func scpSources() adapter.SCPSources {
	return adapter.SCPSources{
		AMF: &amffactory.Config{Configuration: &amffactory.Configuration{
			Sbi: &amffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.18", BindingIPv4: "127.0.0.18", Port: 8000}}},
		AUSF: &ausffactory.Config{Configuration: &ausffactory.Configuration{
			Sbi: &ausffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.9", BindingIPv4: "127.0.0.9", Port: 8000}}},
		CHF: &chffactory.Config{Configuration: &chffactory.Configuration{
			Sbi: &chffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.113", BindingIPv4: "127.0.0.113", Port: 8000}}},
		NEF: &neffactory.Config{Configuration: &neffactory.Configuration{
			Sbi: &neffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.5", BindingIPv4: "127.0.0.5", Port: 8000}}},
		NSSF: &nssffactory.Config{Configuration: &nssffactory.Configuration{
			Sbi: &nssffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.31", BindingIPv4: "127.0.0.31", Port: 8000}}},
		PCF: &pcffactory.Config{Configuration: &pcffactory.Configuration{
			Sbi: &pcffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.7", BindingIPv4: "127.0.0.7", Port: 8000}}},
		SMF: &smffactory.Config{Configuration: &smffactory.Configuration{
			Sbi: &smffactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.2", BindingIPv4: "127.0.0.2", Port: 8000}}},
		UDM: &udmfactory.Config{Configuration: &udmfactory.Configuration{
			Sbi: &udmfactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.3", BindingIPv4: "127.0.0.3", Port: 8000}}},
		UDR: &udrfactory.Config{Configuration: &udrfactory.Configuration{
			Sbi: &udrfactory.Sbi{Scheme: "http", RegisterIPv4: "127.0.0.4", BindingIPv4: "127.0.0.4", Port: 8000}}},
		UPF: &upffactory.Config{EES: &upffactory.EESConfig{IP: "127.0.0.8", Port: 8088}},
	}
}

func scpStaleConfig() *scpfactory.Config {
	return &scpfactory.Config{Configuration: &scpfactory.Configuration{
		AmfUri: "old-amf", AusfUri: "old-ausf", ChfUri: "old-chf", NefUri: "old-nef", NssfUri: "old-nssf",
		PcfUri: "old-pcf", SmfUri: "old-smf", UdmUri: "old-udm", UdrUri: "old-udr", UpfUri: "old-upf",
	}}
}

func scpURIs(c *scpfactory.Configuration) map[string]string {
	return map[string]string{
		"amfUri": c.AmfUri, "ausfUri": c.AusfUri, "chfUri": c.ChfUri, "nefUri": c.NefUri, "nssfUri": c.NssfUri,
		"pcfUri": c.PcfUri, "smfUri": c.SmfUri, "udmUri": c.UdmUri, "udrUri": c.UdrUri, "upfUri": c.UpfUri,
	}
}

func wantSCPURIs(scheme string) map[string]string {
	return map[string]string{
		"amfUri": scheme + "://127.0.0.18:8000", "ausfUri": scheme + "://127.0.0.9:8000",
		"chfUri": scheme + "://127.0.0.113:8000", "nefUri": scheme + "://127.0.0.5:8000",
		"nssfUri": scheme + "://127.0.0.31:8000", "pcfUri": scheme + "://127.0.0.7:8000",
		"smfUri": scheme + "://127.0.0.2:8000", "udmUri": scheme + "://127.0.0.3:8000",
		"udrUri": scheme + "://127.0.0.4:8000", "upfUri": "http://127.0.0.8:8088",
	}
}

func TestSCPDerivesURIsWithoutGlobalBlock(t *testing.T) {
	cfg, r := scpStaleConfig(), &adapter.Recorder{}
	a := adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(scpSources())}
	require.NoError(t, a.Apply(nil, cfg, r))
	assert.Equal(t, wantSCPURIs("http"), scpURIs(cfg.Configuration))

	require.Len(t, r.Changes, 10, "every changed URI is recorded")
	assert.Equal(t, adapter.Change{NF: adapter.SCP, Path: "amfUri", Old: "old-amf", New: "http://127.0.0.18:8000"},
		r.Changes[0])
	assert.Equal(t, adapter.Change{NF: adapter.SCP, Path: "upfUri", Old: "old-upf", New: "http://127.0.0.8:8088"},
		r.Changes[9])
}

func TestSCPDerivesURIsWithEmptyGlobalBlock(t *testing.T) {
	cfg := scpStaleConfig()
	a := adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(scpSources())}
	require.NoError(t, a.Apply(&global.Global{}, cfg, &adapter.Recorder{}))
	assert.Equal(t, wantSCPURIs("http"), scpURIs(cfg.Configuration))
}

func TestSCPSbiSchemeSwitch(t *testing.T) {
	a := adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(scpSources())}

	cfg := scpStaleConfig()
	require.NoError(t, a.Apply(&global.Global{SbiScheme: ptr("https")}, cfg, &adapter.Recorder{}))
	assert.Equal(t, wantSCPURIs("https"), scpURIs(cfg.Configuration), "SBI URIs follow global.sbiScheme; UPF EES stays http")

	// Without global.sbiScheme each NF's own scheme is used.
	src := scpSources()
	src.UDM.Configuration.Sbi.Scheme = "https"
	cfg = scpStaleConfig()
	require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(&global.Global{}, cfg, &adapter.Recorder{}))
	assert.Equal(t, "https://127.0.0.3:8000", cfg.Configuration.UdmUri)
	assert.Equal(t, "http://127.0.0.2:8000", cfg.Configuration.SmfUri)
}

func TestSCPBindingFallsBackToRegisterIP(t *testing.T) {
	for _, binding := range []string{"", "0.0.0.0", "::"} {
		t.Run("binding="+binding, func(t *testing.T) {
			src := scpSources()
			src.AMF.Configuration.Sbi.BindingIPv4 = binding
			src.AMF.Configuration.Sbi.RegisterIPv4 = "127.0.0.99"
			cfg := scpStaleConfig()
			require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, &adapter.Recorder{}))
			assert.Equal(t, "http://127.0.0.99:8000", cfg.Configuration.AmfUri)
		})
	}

	t.Run("binding wins over a register IP that points elsewhere", func(t *testing.T) {
		src := scpSources()
		src.AMF.Configuration.Sbi.BindingIPv4 = "127.0.0.18"
		src.AMF.Configuration.Sbi.RegisterIPv4 = "127.0.0.6" // e.g. SCP itself
		cfg := scpStaleConfig()
		require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, &adapter.Recorder{}))
		assert.Equal(t, "http://127.0.0.18:8000", cfg.Configuration.AmfUri)
	})
}

func TestSCPPortDefaultsTo8000(t *testing.T) {
	src := scpSources()
	src.SMF.Configuration.Sbi.Port = 0
	src.PCF.Configuration.Sbi.Port = 8123
	cfg := scpStaleConfig()
	require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, &adapter.Recorder{}))
	assert.Equal(t, "http://127.0.0.2:8000", cfg.Configuration.SmfUri)
	assert.Equal(t, "http://127.0.0.7:8123", cfg.Configuration.PcfUri)
}

func TestSCPKeepsURIWhenNFBlockIsAbsent(t *testing.T) {
	src := scpSources()
	src.AUSF = nil
	src.NSSF.Configuration.Sbi = nil // block present but no sbi section
	src.UPF = nil
	cfg, r := scpStaleConfig(), &adapter.Recorder{}
	require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, r))

	got := scpURIs(cfg.Configuration)
	assert.Equal(t, "old-ausf", got["ausfUri"])
	assert.Equal(t, "old-nssf", got["nssfUri"])
	assert.Equal(t, "old-upf", got["upfUri"])
	assert.Equal(t, "http://127.0.0.18:8000", got["amfUri"])
	assert.Len(t, r.Changes, 7)
}

func TestSCPUPFUsesEES(t *testing.T) {
	t.Run("ees address", func(t *testing.T) {
		src := scpSources()
		src.UPF.EES = &upffactory.EESConfig{IP: "10.0.0.8", Port: 9000}
		cfg := scpStaleConfig()
		require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, &adapter.Recorder{}))
		assert.Equal(t, "http://10.0.0.8:9000", cfg.Configuration.UpfUri)
	})
	t.Run("port 0 means 8088", func(t *testing.T) {
		src := scpSources()
		src.UPF.EES.Port = 0
		cfg := scpStaleConfig()
		require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, &adapter.Recorder{}))
		assert.Equal(t, "http://127.0.0.8:8088", cfg.Configuration.UpfUri)
	})
	t.Run("no ees section or no ip keeps the value", func(t *testing.T) {
		for _, ees := range []*upffactory.EESConfig{nil, {Port: 8088}} {
			src := scpSources()
			src.UPF.EES = ees
			cfg := scpStaleConfig()
			require.NoError(t, adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(src)}.Apply(nil, cfg, &adapter.Recorder{}))
			assert.Equal(t, "old-upf", cfg.Configuration.UpfUri)
		}
	})
	t.Run("global sbiScheme does not touch the EES scheme", func(t *testing.T) {
		cfg := scpStaleConfig()
		a := adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(scpSources())}
		require.NoError(t, a.Apply(&global.Global{SbiScheme: ptr("https")}, cfg, &adapter.Recorder{}))
		assert.Equal(t, "http://127.0.0.8:8088", cfg.Configuration.UpfUri)
	})
}

func TestSCPNoRecordWhenURIAlreadyMatches(t *testing.T) {
	cfg, r := scpStaleConfig(), &adapter.Recorder{}
	a := adapter.SCPAdapter{Anchor: adapter.NewSCPAnchor(scpSources())}
	require.NoError(t, a.Apply(nil, cfg, r))
	r2 := &adapter.Recorder{}
	require.NoError(t, a.Apply(nil, cfg, r2))
	assert.Empty(t, r2.Changes)
}

func TestSCPWithoutAnchorKeepsURIs(t *testing.T) {
	cfg := scpStaleConfig()
	require.NoError(t, adapter.SCPAdapter{}.Apply(&global.Global{SbiScheme: ptr("https")}, cfg, &adapter.Recorder{}))
	assert.Equal(t, "old-amf", cfg.Configuration.AmfUri)
}

// TestSCPValidateSample: the sample scp block of config/global-config.yaml
// is accepted, and breaking a field the NF itself checks is rejected.
func TestSCPValidateSample(t *testing.T) {
	cfg := sampleInput(t, "scp").SCP
	// The sample leaves the NF URIs empty: the generator derives them.
	for _, u := range []*string{
		&cfg.Configuration.AmfUri, &cfg.Configuration.AusfUri, &cfg.Configuration.ChfUri,
		&cfg.Configuration.NefUri, &cfg.Configuration.NssfUri, &cfg.Configuration.PcfUri,
		&cfg.Configuration.SmfUri, &cfg.Configuration.UdmUri, &cfg.Configuration.UdrUri,
		&cfg.Configuration.UpfUri,
	} {
		*u = "http://127.0.0.1:8000"
	}
	require.NoError(t, adapter.SCPAdapter{}.Validate(cfg), "the sample block is valid")

	cfg.Configuration.AmfUri = ""
	err := adapter.SCPAdapter{}.Validate(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid AmfUri")
}
