package yamlutil_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/free5gc/config/cfg-generator/internal/yamlutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadStrictAndDecode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.yaml")
	require.NoError(t, os.WriteFile(path, []byte("mcc: 001\nmnc: 01\nsd: 010203\n"), 0o600))
	var envelope struct{ Mcc, Mnc, Sd string }
	data, err := yamlutil.ReadStrict(path, &envelope)
	require.NoError(t, err)
	assert.Equal(t, "001", envelope.Mcc)
	assert.Equal(t, "01", envelope.Mnc)
	assert.Equal(t, "010203", envelope.Sd)
	var nf struct{ Mcc string }
	require.NoError(t, yamlutil.Decode(data, &nf), "NF decoding remains lenient")
	assert.Equal(t, envelope.Mcc, nf.Mcc)
	for _, input := range []string{"mcc: 001\nunknown: x\n", "mcc: 001\nmcc: 002\n", "mcc: [broken\n"} {
		require.NoError(t, os.WriteFile(path, []byte(input), 0o600))
		_, err = yamlutil.ReadStrict(path, &envelope)
		require.Error(t, err)
		assert.Contains(t, err.Error(), path)
	}
	_, err = yamlutil.ReadStrict(filepath.Join(t.TempDir(), "missing.yaml"), &envelope)
	require.Error(t, err)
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
