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
	neffactory "github.com/free5gc/nef/pkg/factory"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	scpfactory "github.com/free5gc/scp/pkg/factory"
	smffactory "github.com/free5gc/smf/pkg/factory"
	udmfactory "github.com/free5gc/udm/pkg/factory"
	udrfactory "github.com/free5gc/udr/pkg/factory"
	webuifactory "github.com/free5gc/webconsole/backend/factory"
)

// TestNrfCertPemAppliesToEveryNF checks that Global.NrfCertPem, which the
// generator derives from the NRF block's sbi.cert.pem, reaches each of
// the 11 NFs, both when the NF block already has a value and when it has none.
func TestNrfCertPemAppliesToEveryNF(t *testing.T) {
	// run applies g to a fresh config whose nrfCertPem is old and returns the
	// resulting value.
	cases := []struct {
		nf  adapter.NFName
		run func(g *global.Global, old string, r *adapter.Recorder) (string, error)
	}{
		{adapter.AMF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &amffactory.Config{Configuration: &amffactory.Configuration{NrfCertPem: old}}
			err := adapter.AMFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.AUSF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &ausffactory.Config{Configuration: &ausffactory.Configuration{NrfCertPem: old}}
			err := adapter.AUSFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.CHF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &chffactory.Config{Configuration: &chffactory.Configuration{NrfCertPem: old}}
			err := adapter.CHFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.NEF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &neffactory.Config{Configuration: &neffactory.Configuration{NrfCertPem: old}}
			err := adapter.NEFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.NSSF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &nssffactory.Config{Configuration: &nssffactory.Configuration{NrfCertPem: old}}
			err := adapter.NSSFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.PCF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &pcffactory.Config{Configuration: &pcffactory.Configuration{NrfCertPem: old}}
			err := adapter.PCFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.SCP, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &scpfactory.Config{Configuration: &scpfactory.Configuration{NrfCertPem: old}}
			err := adapter.SCPAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.SMF, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &smffactory.Config{Configuration: &smffactory.Configuration{NrfCertPem: old}}
			err := adapter.SMFAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.UDM, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &udmfactory.Config{Configuration: &udmfactory.Configuration{NrfCertPem: old}}
			err := adapter.UDMAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.UDR, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &udrfactory.Config{Configuration: &udrfactory.Configuration{NrfCertPem: old}}
			err := adapter.UDRAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
		{adapter.WEBUI, func(g *global.Global, old string, r *adapter.Recorder) (string, error) {
			c := &webuifactory.Config{Configuration: &webuifactory.Configuration{NrfCertPem: old}}
			err := adapter.WebUIAdapter{}.Apply(g, c, r)
			return c.Configuration.NrfCertPem, err
		}},
	}
	require.Len(t, cases, 11)

	g := &global.Global{NrfCertPem: ptr("cert/new.pem")}
	for _, tc := range cases {
		t.Run(string(tc.nf)+"/overrides", func(t *testing.T) {
			r := &adapter.Recorder{}
			got, err := tc.run(g, "cert/old.pem", r)
			require.NoError(t, err)
			assert.Equal(t, "cert/new.pem", got)
			assert.Equal(t, []adapter.Change{
				{NF: tc.nf, Path: "nrfCertPem", Old: "cert/old.pem", New: "cert/new.pem"},
			}, r.Changes)
		})
		t.Run(string(tc.nf)+"/sets when the block has none", func(t *testing.T) {
			got, err := tc.run(g, "", &adapter.Recorder{})
			require.NoError(t, err)
			assert.Equal(t, "cert/new.pem", got)
		})
		t.Run(string(tc.nf)+"/kept when not provided", func(t *testing.T) {
			r := &adapter.Recorder{}
			got, err := tc.run(&global.Global{}, "cert/old.pem", r)
			require.NoError(t, err)
			assert.Equal(t, "cert/old.pem", got)
			assert.Empty(t, r.Changes)
		})
	}
}
