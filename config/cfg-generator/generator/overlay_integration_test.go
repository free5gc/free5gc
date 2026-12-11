package generator_test

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	amffactory "github.com/free5gc/amf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/generator"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	n3iwffactory "github.com/free5gc/n3iwf/pkg/factory"
	tngffactory "github.com/free5gc/tngf/pkg/factory"
)

// testOverlay is the overlay make generate-config uses for test environments.
const testOverlay = "../../global-config.test.yaml"

// TestIntegrationOverlayFollowsGlobal generates the test-environment configs from
// the sample overlay: they take the test addresses and the global values the
// overlay patches from the overlay, and every other global value from the
// base global block.
func TestIntegrationOverlayFollowsGlobal(t *testing.T) {
	out := t.TempDir()
	res, err := generator.Run(generator.Options{
		InputPath: writeAllInput(t, `global:
  plmn: {mcc: "001", mnc: "01"}
  snssaiList:
    - {sst: 1, sd: "0000AA"}
    - {sst: 2, sd: "0000BB"}`),
		OverlayPath: testOverlay,
		Suffix:      ".test",
		OutDir:      out,
		Strict:      true,
	})
	require.NoError(t, err)
	want := []string{
		"upfcfg.test.yaml", "nrfcfg.test.yaml", "amfcfg.test.yaml", "smfcfg.test.yaml",
		"udrcfg.test.yaml", "pcfcfg.test.yaml", "udmcfg.test.yaml", "nssfcfg.test.yaml",
		"ausfcfg.test.yaml", "chfcfg.test.yaml", "nefcfg.test.yaml", "scpcfg.test.yaml",
		"bsfcfg.test.yaml", "n3iwfcfg.test.yaml", "tngfcfg.test.yaml",
		"amfcfg1.test.yaml", "amfcfg2.test.yaml", "upfcfg1.test.yaml",
	}
	assert.Equal(t, want, res.Files)
	sorted := append([]string(nil), want...)
	sort.Strings(sorted)
	assert.Equal(t, sorted, sortedKeys(snapshot(t, out)), "only the overlay's NFs, nothing else")

	upf, err := upffactory.ReadConfig(filepath.Join(out, "upfcfg.test.yaml"))
	require.NoError(t, err, "UPF accepts the generated test config")
	assert.Equal(t, "10.200.200.101", upf.Pfcp.Addr)
	assert.Equal(t, "10.200.200.102", upf.Gtpu.IfList[0].Addr)
	require.Len(t, upf.DnnList, 1, "the overlay list replaces the two sample pools")
	assert.Equal(t, "10.60.0.0/16", upf.DnnList[0].Cidr)
	assert.Nil(t, upf.EES, "null removes the ees block")

	amf, err := amffactory.ReadConfig(filepath.Join(out, "amfcfg.test.yaml"))
	require.NoError(t, err)
	c := amf.Configuration
	assert.Equal(t, "001", c.PlmnSupportList[0].PlmnId.Mcc, "base global PLMN reaches the test config")
	assert.Equal(t, "fedcba", c.PlmnSupportList[0].SNssaiList[0].Sd, "overlay global slices replace the base ones")
	require.Len(t, c.SupportTAIList, 2, "global tac: null keeps both AMF TAIs")
	assert.Equal(t, "000011", c.SupportTAIList[1].Tac)
	assert.Equal(t, "../cert/nrf.pem", c.NrfCertPem, "nrfCertPem derived from the overlay NRF cert")

	n3iwf, err := n3iwffactory.ReadConfig(filepath.Join(out, "n3iwfcfg.test.yaml"))
	require.NoError(t, err)
	info := n3iwf.Configuration.N3IWFInfo
	assert.Equal(t, "001", info.GlobalN3IWFID.PLMNID.Mcc, "global PLMN reaches the test config")
	assert.Equal(t, "fedcba", info.SupportedTAList[0].BroadcastPLMNList[0].TAISliceSupportList[0].SNSSAI.SD)
	assert.Equal(t, "192.168.127.1", n3iwf.Configuration.IKEBindAddr)
	assert.Equal(t, "10.200.200.1", n3iwf.Configuration.AMFSCTPAddresses[0].IPAddresses[0])

	tngf, err := tngffactory.ReadConfig(filepath.Join(out, "tngfcfg.test.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "001", tngf.Configuration.TNGFInfo.GlobalTNGFID.PLMNID.Mcc)
	assert.Equal(t, "192.168.127.1", tngf.Configuration.RadiusBindAddr)
	assert.Equal(t, "10.200.200.2", tngf.Configuration.GTPBindAddr)

	// Instances extend the overlaid NF block and follow global like it.
	amf1, err := amffactory.ReadConfig(filepath.Join(out, "amfcfg1.test.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "AMF", amf1.Configuration.AmfName, "amf1 inherits the amf block")
	assert.Equal(t, "fedcba", amf1.Configuration.PlmnSupportList[0].SNssaiList[0].Sd)
	assert.Equal(t, "cert/nrf.pem", amf1.Configuration.NrfCertPem, "an instance keeps the nrfCertPem it writes")
	amf2, err := amffactory.ReadConfig(filepath.Join(out, "amfcfg2.test.yaml"))
	require.NoError(t, err)
	c2 := amf2.Configuration
	assert.Equal(t, "AMF2", c2.AmfName)
	assert.Equal(t, "cafe01", c2.ServedGumaiList[0].AmfId)
	assert.Equal(t, "001", c2.ServedGumaiList[0].PlmnId.Mcc, "global PLMN reaches the instance")
	require.Len(t, c2.PlmnSupportList[0].SNssaiList, 1)
	assert.Equal(t, "112233", c2.PlmnSupportList[0].SNssaiList[0].Sd, "mapped by value through the amf block")
	upf1, err := upffactory.ReadConfig(filepath.Join(out, "upfcfg1.test.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "10.200.200.102", upf1.Pfcp.Addr)
	assert.Equal(t, "10.200.200.102", upf1.Gtpu.IfList[0].Addr, "inherited from the overlaid upf block")
}

func TestIntegrationOverlayRequiresSuffix(t *testing.T) {
	out := t.TempDir()
	_, err := generator.Run(generator.Options{
		InputPath: writeAllInput(t, ""), OverlayPath: testOverlay, OutDir: out,
	})
	require.Error(t, err)
	assert.Equal(t, 1, generator.ExitCode(err))
	assert.Contains(t, err.Error(), "--overlay requires --suffix")
	assert.Empty(t, snapshot(t, out))
}

func TestIntegrationOverlayTypoStopsGeneration(t *testing.T) {
	for _, tc := range []struct{ name, overlay, want string }{
		{"NF block", "upf:\n  pfcp:\n    adress: 10.0.0.1\n", "unknown key upf.pfcp.adress"},
		{"global block", "global:\n  tacc: \"000002\"\nupf:\n  ees: null\n", "tacc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			_, err := generator.Run(generator.Options{
				InputPath:   writeAllInput(t, ""),
				OverlayPath: writeFile(t, "overlay.yaml", tc.overlay),
				Suffix:      ".test", OutDir: out,
			})
			require.Error(t, err)
			assert.Equal(t, 1, generator.ExitCode(err))
			assert.Contains(t, err.Error(), tc.want)
			assert.Empty(t, snapshot(t, out))
		})
	}
}

// TestIntegrationOverlayPatchesGlobal overrides global values from the overlay; the
// generated config follows the merged global block.
func TestIntegrationOverlayPatchesGlobal(t *testing.T) {
	out := t.TempDir()
	_, err := generator.Run(generator.Options{
		InputPath: writeAllInput(t, `global:
  plmn: {mcc: "001", mnc: "01"}`),
		OverlayPath: writeFile(t, "overlay.yaml", "global:\n  plmn: {mnc: \"02\"}\nn3iwf: {}\n"),
		Suffix:      ".test", OutDir: out, Strict: true,
	})
	require.NoError(t, err)
	n3iwf, err := n3iwffactory.ReadConfig(filepath.Join(out, "n3iwfcfg.test.yaml"))
	require.NoError(t, err)
	plmn := n3iwf.Configuration.N3IWFInfo.GlobalN3IWFID.PLMNID
	assert.Equal(t, "001", plmn.Mcc, "base global value kept")
	assert.Equal(t, "02", plmn.Mnc, "overlay global value applied")
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
