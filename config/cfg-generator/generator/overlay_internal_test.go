package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const overlayBase = `global:
  plmn: {mcc: "208", mnc: "93"}
upf:
  pfcp:
    addr: 127.0.0.8
    nodeID: 127.0.0.8
  dnnList:
    - dnn: internet
      cidr: 10.60.0.0/16
    - dnn: internet
      cidr: 10.61.0.0/16
  ees:
    enabled: false
amf:
  configuration:
    plmnSupportList:
      - snssaiList:
          - sst: 1
            sd: 010203
`

func overlayFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "overlay.yaml")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

func TestApplyOverlayMergeRules(t *testing.T) {
	out, outputs, err := applyOverlay([]byte(overlayBase), "base.yaml", overlayFile(t, `upf:
  pfcp:
    addr: 10.200.200.101
  dnnList:
    - dnn: internet
      cidr: 10.60.0.0/16
  ees: null
`))
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"upf": true}, outputs, "only the named block is generated")
	assert.Equal(t, `global:
  plmn: {mcc: "208", mnc: "93"}
upf:
  pfcp:
    addr: 10.200.200.101
    nodeID: 127.0.0.8
  dnnList:
    - dnn: internet
      cidr: 10.60.0.0/16
amf:
  configuration:
    plmnSupportList:
      - snssaiList:
          - sst: 1
            sd: 010203
`, string(out), "maps merge, lists replace, null removes, unnamed NF blocks stay as sources")
}

func TestApplyOverlayPatchesGlobalAndAddsKeys(t *testing.T) {
	out, _, err := applyOverlay([]byte(overlayBase), "base.yaml", overlayFile(t, `global:
  plmn: {mnc: "01"}
  tac: "000002"
upf:
  pfcp:
    retransmissionTimeout: 1s
  logger:
    enable: true
    level: null
`))
	require.NoError(t, err)
	assert.Equal(t, `global:
  plmn: {mcc: "208", mnc: "01"}
  tac: "000002"
upf:
  pfcp:
    addr: 127.0.0.8
    nodeID: 127.0.0.8
    retransmissionTimeout: 1s
  dnnList:
    - dnn: internet
      cidr: 10.60.0.0/16
    - dnn: internet
      cidr: 10.61.0.0/16
  ees:
    enabled: false
  logger:
    enable: true
amf:
  configuration:
    plmnSupportList:
      - snssaiList:
          - sst: 1
            sd: 010203
`, string(out), "global merges like an NF block; new keys are added without their null members")
}

func TestApplyOverlayNamesInstances(t *testing.T) {
	out, outputs, err := applyOverlay([]byte(overlayBase), "base.yaml", overlayFile(t, "upf2:\n  pfcp: {addr: 10.0.0.2}\n"))
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"upf2": true}, outputs, "an overlay may generate only instances")
	assert.Contains(t, string(out), "upf2:\n  pfcp: {addr: 10.0.0.2}", "added as is; expandInstances merges it later")
}

func TestApplyOverlayNullForAbsentKeyIsNoop(t *testing.T) {
	out, _, err := applyOverlay([]byte(overlayBase), "base.yaml", overlayFile(t, "global:\n  tac: null\nupf:\n  ees: null\n"))
	require.NoError(t, err)
	assert.NotContains(t, string(out), "tac")
	assert.NotContains(t, string(out), "ees")
}

func TestApplyOverlayKeepsScalarText(t *testing.T) {
	out, _, err := applyOverlay([]byte(overlayBase), "base.yaml",
		overlayFile(t, "amf:\n  configuration:\n    plmnSupportList:\n      - snssaiList:\n          - sst: 1\n            sd: 010203\n"))
	require.NoError(t, err)
	assert.Contains(t, string(out), "sd: 010203", "not decoded as the octal number 4227")
}

func TestApplyOverlayRejects(t *testing.T) {
	for _, tc := range []struct {
		name, overlay, want string
	}{
		{"NF block absent from base", "smf:\n  configuration: {}\n", "smf: no such NF block in base.yaml"},
		{"instance without its NF block", "smf2:\n  configuration: {}\n", "smf2 extends the smf block, which base.yaml lacks"},
		{"instance number with a leading zero", "upf01:\n  pfcp: {}\n", `unsupported top-level key "upf01"`},
		{"unsupported NF", "smsf:\n  info: {}\n", `unsupported top-level key "smsf"`},
		{"empty overlay", "", "overlay names no NF block"},
		{"global only", "global:\n  tac: \"000002\"\n", "overlay names no NF block"},
		{"not a mapping", "- upf\n", "top level must be a mapping"},
		{"YAML syntax", "upf: [\n", "overlay.yaml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := applyOverlay([]byte(overlayBase), "base.yaml", overlayFile(t, tc.overlay))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
	_, _, err := applyOverlay([]byte(overlayBase), "base.yaml", filepath.Join(t.TempDir(), "missing.yaml"))
	assert.Error(t, err, "missing overlay file")
}

func TestWithSuffix(t *testing.T) {
	assert.Equal(t, "upfcfg.test.yaml", withSuffix("upfcfg.yaml", ".test"))
	assert.Equal(t, "upfcfg.yaml", withSuffix("upfcfg.yaml", ""))
}
