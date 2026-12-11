package generator

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type probeInner struct {
	Addr string `yaml:"addr"`
}

type probeCustom struct{ v string }

func (c *probeCustom) UnmarshalYAML(unmarshal func(interface{}) error) error { return unmarshal(&c.v) }

type probeConfig struct {
	Named         string                 `yaml:"named,omitempty"`
	Untagged      int                    // yaml.v2 key: "untagged"
	Skipped       string                 `yaml:"-"`
	Ptr           *probeInner            `yaml:"ptr"`
	List          []probeInner           `yaml:"list"`
	ByName        map[string]*probeInner `yaml:"byName"`
	Custom        probeCustom            `yaml:"custom"`
	Timeout       *time.Duration         `yaml:"timeout"`
	probeEmbedded `yaml:",inline"`
}

type probeEmbedded struct {
	Shared string `yaml:"shared"`
}

func probe(t *testing.T, doc string) []string {
	t.Helper()
	var n yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(doc), &n))
	return unknownKeys(n.Content[0], reflect.TypeOf(probeConfig{}), "nf")
}

func TestUnknownKeysAcceptsWhatYAMLv2Reads(t *testing.T) {
	assert.Empty(t, probe(t, `
named: a
untagged: 1
ptr: {addr: x}
list: [{addr: y}]
byName: {any: {addr: z}}
custom: {whatever: 1}
timeout: 1s
shared: inline
`))
}

func TestUnknownKeysReportsEveryPath(t *testing.T) {
	assert.Equal(t, []string{
		"nf.Named",
		"nf.skipped",
		"nf.ptr.adr",
		"nf.list[1].adress",
		"nf.byName.any.ip",
	}, probe(t, `
Named: wrong case
skipped: dash-tagged field
ptr: {adr: x}
list: [{addr: ok}, {adress: y}]
byName: {any: {ip: z}}
`))
}

func TestUnknownKeysWholeInputType(t *testing.T) {
	errs, err := unknownNFKeys([]byte(`
global: {}
upf:
  pfcp:
    adress: 1.2.3.4
amf:
  configuration:
    ngapIpList: [127.0.0.18]
    servedGuamiList: [{plmnId: {mcc: "208", mnc: "93"}, amfIdd: cafe00}]
`), "in.yaml")
	require.NoError(t, err)
	require.Len(t, errs, 2)
	assert.EqualError(t, errs[0],
		"in.yaml: unknown key amf.configuration.servedGuamiList[0].amfIdd: the NF does not read it; fix or remove it")
	assert.EqualError(t, errs[1], "in.yaml: unknown key upf.pfcp.adress: the NF does not read it; fix or remove it")
}
