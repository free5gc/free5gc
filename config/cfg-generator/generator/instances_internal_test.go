package generator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNfOf(t *testing.T) {
	cases := []struct {
		key, nf, n string
		ok         bool
	}{
		{key: "amf", nf: "amf", ok: true},
		{key: "amf2", nf: "amf", n: "2", ok: true},
		{key: "upf10", nf: "upf", n: "10", ok: true},
		{key: "n3iwf", nf: "n3iwf", ok: true},
		{key: "n3iwf3", nf: "n3iwf", n: "3", ok: true},
		{key: "upf01"},
		{key: "upf0"},
		{key: "amfx"},
		{key: "amf-2"},
		{key: "global"},
		{key: "smsf1"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			nf, n, ok := nfOf(tc.key)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.nf, nf)
			assert.Equal(t, tc.n, n)
		})
	}
}

func TestInstanceFile(t *testing.T) {
	assert.Equal(t, "amfcfg2.yaml", instanceFile("amfcfg.yaml", "2"))
	assert.Equal(t, "upfcfg2.test.yaml", withSuffix(instanceFile("upfcfg.yaml", "2"), ".test"))
}

const instanceBase = `amf:
  configuration:
    amfName: AMF
    ngapIpList: [127.0.0.1]
    plmnSupportList:
      - snssaiList:
          - {sst: 1, sd: 010203}
    nrfCertPem: x
`

func TestExpandInstances(t *testing.T) {
	t.Run("no instance leaves the input as is", func(t *testing.T) {
		out, own, err := expandInstances([]byte(instanceBase), "in.yaml")
		require.NoError(t, err)
		assert.Equal(t, instanceBase, string(out))
		assert.Empty(t, own)
	})

	t.Run("an instance is its NF block merged with what differs", func(t *testing.T) {
		out, own, err := expandInstances([]byte(instanceBase+`amf2:
  configuration:
    amfName: AMF2
    ngapIpList: [127.0.0.50]
    nrfCertPem: null
amf3:
amf4:
  configuration:
    nrfCertPem: own.pem
`), "in.yaml")
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{"amf4": true}, own, "only amf4 writes nrfCertPem")
		root, err := documentMap(out, "out")
		require.NoError(t, err)
		amf2, err := encodeNode(root.Content[3])
		require.NoError(t, err)
		assert.Equal(t, `configuration:
  amfName: AMF2
  ngapIpList: [127.0.0.50]
  plmnSupportList:
    - snssaiList:
        - {sst: 1, sd: 010203}
`, string(amf2), "maps merge, lists replace, null removes, scalar text is kept")
		amf3, err := encodeNode(root.Content[5])
		require.NoError(t, err)
		assert.Contains(t, string(amf3), "amfName: AMF\n", "an empty instance is a copy of its NF block")
		assert.Contains(t, string(out), "amf:\n  configuration:\n    amfName: AMF\n", "the NF block itself is untouched")
	})

	t.Run("errors", func(t *testing.T) {
		for _, tc := range []struct{ name, in, want string }{
			{"missing NF block", "smf2:\n  configuration: {}\n", "smf2 extends the smf block, which is missing"},
			{"not a mapping", instanceBase + "amf2: [a]\n", "amf2 must be a mapping of what differs from amf"},
			{"syntax", "amf2: [\n", "in.yaml"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, _, err := expandInstances([]byte(tc.in), "in.yaml")
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.want)
			})
		}
	})
}
