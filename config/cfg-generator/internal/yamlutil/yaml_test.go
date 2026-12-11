package yamlutil_test

import (
	"sync"
	"testing"

	"github.com/free5gc/config/cfg-generator/internal/yamlutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeStrictAndDecode(t *testing.T) {
	data := []byte("mcc: 001\nmnc: 01\nsd: 010203\n")
	var envelope struct{ Mcc, Mnc, Sd string }
	require.NoError(t, yamlutil.DecodeStrict(data, "input.yaml", &envelope))
	assert.Equal(t, "001", envelope.Mcc)
	assert.Equal(t, "01", envelope.Mnc)
	assert.Equal(t, "010203", envelope.Sd)
	var nf struct{ Mcc string }
	require.NoError(t, yamlutil.Decode(data, &nf), "NF decoding remains lenient")
	assert.Equal(t, envelope.Mcc, nf.Mcc)

	cases := map[string]string{
		"unknown key":   "mcc: 001\nunknown: x\n",
		"duplicate key": "mcc: 001\nmcc: 002\n",
		"syntax error":  "mcc: [broken\n",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			err := yamlutil.DecodeStrict([]byte(input), "input.yaml", &envelope)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "input.yaml")
		})
	}
}

func TestEncodeAndClone(t *testing.T) {
	type config struct {
		sync.RWMutex
		Mnc  string   `yaml:"mnc"`
		Sd   string   `yaml:"sd"`
		Dnns []string `yaml:"dnns"`
	}
	original := &config{Mnc: "01", Sd: "010203", Dnns: []string{"ims"}}
	data, err := yamlutil.Encode(original, "rwmutex")
	require.NoError(t, err)
	assert.NotContains(t, string(data), "rwmutex")
	assert.Contains(t, string(data), `mnc: "01"`)
	assert.Contains(t, string(data), `sd: "010203"`)
	copy, err := yamlutil.Clone(original)
	require.NoError(t, err)
	copy.Dnns[0] = "changed"
	assert.Equal(t, "ims", original.Dnns[0])
	_, err = yamlutil.Encode(make(chan int))
	require.Error(t, err, "unsupported YAML values return errors instead of panicking")
}
