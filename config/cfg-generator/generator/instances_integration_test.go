package generator_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	amffactory "github.com/free5gc/amf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/generator"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	smffactory "github.com/free5gc/smf/pkg/factory"
)

const multiUPFOverlay = "../../global-config.multiupf.yaml"

// amf2Block is an extra AMF that serves only the second sample slice.
const amf2Block = `
amf2:
  configuration:
    amfName: AMF2
    ngapIpList: [127.0.0.50]
    sbi: {registerIPv4: 127.0.0.19, bindingIPv4: 127.0.0.19}
    servedGuamiList:
      - plmnId: {mcc: "208", mnc: "93"}
        amfId: cafe01
    plmnSupportList:
      - plmnId: {mcc: "208", mnc: "93"}
        snssaiList:
          - {sst: 1, sd: "112233"}
`

func TestIntegrationInstanceInInput(t *testing.T) {
	out := t.TempDir()
	res, err := run(t, writeAllInput(t, `global:
  plmn: {mcc: "001", mnc: "01"}
  snssaiList:
    - {sst: 1, sd: 0000AA}
    - {sst: 1, sd: 0000BB}`+amf2Block), out)
	require.NoError(t, err)
	assert.Equal(t, "amfcfg2.yaml", res.Files[len(res.Files)-1], "instances come after the NF blocks")
	requireAcceptedByNFs(t, out)

	amf2, err := amffactory.ReadConfig(filepath.Join(out, "amfcfg2.yaml"))
	require.NoError(t, err)
	c := amf2.Configuration
	assert.Equal(t, "AMF2", c.AmfName)
	assert.Equal(t, "001", c.ServedGumaiList[0].PlmnId.Mcc, "global plmn reaches the instance")
	assert.Equal(t, "001", c.SupportTAIList[0].PlmnId.Mcc, "inherited from the amf block, then mapped")
	require.Len(t, c.PlmnSupportList[0].SNssaiList, 1)
	assert.Equal(t, "0000BB", c.PlmnSupportList[0].SNssaiList[0].Sd, "112233 is the amf block's second slice")
	assert.Equal(t, "cert/nrf.pem", c.NrfCertPem, "derived from the nrf block like the amf block")

	var instance, primary int
	for _, ch := range res.Changes {
		switch ch.NF {
		case "amf2":
			instance++
		case "amf":
			primary++
		}
	}
	assert.Positive(t, instance, "an instance logs under its own key")
	assert.Positive(t, primary)
}

func TestIntegrationInstanceErrors(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{
			name:  "unknown key in an instance",
			input: "amf:\n  configuration: {amfName: AMF}\namf2:\n  configuration: {amfNmae: AMF2}\n",
			want:  "unknown key amf2.configuration.amfNmae",
		},
		{
			name:  "instance without its NF block",
			input: "upf2:\n  pfcp: {addr: 10.0.0.2}\n",
			want:  "upf2 extends the upf block, which is missing",
		},
		{
			name:  "instance number with a leading zero",
			input: "upf:\n  pfcp: {addr: 10.0.0.1}\nupf02:\n  pfcp: {addr: 10.0.0.2}\n",
			want:  `unsupported top-level key "upf02"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run(t, writeFile(t, "input.yaml", tc.input), t.TempDir())
			require.Error(t, err)
			assert.Equal(t, 1, generator.ExitCode(err))
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

// TestIntegrationMultiUPFOverlay generates the repository's multiUPF overlay
// on the sample: only its instances are written, and the NFs accept them.
func TestIntegrationMultiUPFOverlay(t *testing.T) {
	out := t.TempDir()
	res, err := generator.Run(generator.Options{
		InputPath:   writeAllInput(t, ""),
		OverlayPath: multiUPFOverlay,
		Suffix:      ".multiupf",
		OutDir:      out,
		Strict:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"smfcfg1.multiupf.yaml", "upfcfg1.multiupf.yaml", "upfcfg2.multiupf.yaml", "upfcfg3.multiupf.yaml",
		"upfcfg4.multiupf.yaml", "upfcfg5.multiupf.yaml", "upfcfg6.multiupf.yaml",
	}, res.Files)

	smf, err := smffactory.ReadConfig(filepath.Join(out, "smfcfg1.multiupf.yaml"))
	require.NoError(t, err)
	c := smf.Configuration
	assert.True(t, c.ULCL)
	nodes := c.UserPlaneInformation.UPNodes
	assert.Len(t, nodes, 7, "gNB1 and UPF1..UPF6")
	assert.NotContains(t, nodes, "UPF", "null removes the amf block's node")
	require.Len(t, c.SNssaiInfo, 3)
	assert.Equal(t, "112234", c.SNssaiInfo[2].SNssai.Sd, "snssaiList: null keeps the ULCL slices")
	assert.Equal(t, "cert/nrf.pem", c.NrfCertPem, "derived from the default nrf block")

	for i, cidr := range []string{"10.60.0.0/16", "10.60.0.0/16", "10.61.0.0/16", "10.62.0.0/16", "10.63.0.0/16", "10.64.0.0/16"} {
		name := filepath.Join(out, "upfcfg"+string(rune('1'+i))+".multiupf.yaml")
		upf, err := upffactory.ReadConfig(name)
		require.NoError(t, err, name)
		addr := "10.200.200.10" + string(rune('1'+i))
		assert.Equal(t, addr, upf.Pfcp.Addr, name)
		assert.Equal(t, addr, upf.Gtpu.IfList[0].Addr, name)
		assert.Equal(t, cidr, upf.DnnList[0].Cidr, name)
		assert.Nil(t, upf.EES, "%s: null removes the ees block", name)
	}
}
