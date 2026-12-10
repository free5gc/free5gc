package adapter_test

import (
	"testing"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	"github.com/free5gc/openapi/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNSSFSlicesMustExistInEachSupportedPLMN(t *testing.T) {
	wanted := models.Snssai{Sst: 3, Sd: "222222"}
	other := models.Snssai{Sst: 1, Sd: "010203"}
	for _, tc := range []struct {
		name    string
		lists   [][]models.Snssai
		missing bool
	}{
		{"existing slice with extra NSSF slices", [][]models.Snssai{{wanted, other}}, false},
		{"missing slice", [][]models.Snssai{{other}}, true},
		{"missing from second PLMN", [][]models.Snssai{{wanted}, {other}}, true},
		{"no supported PLMN", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &nssffactory.Configuration{}
			for _, list := range tc.lists {
				c.SupportedNssaiInPlmnList = append(c.SupportedNssaiInPlmnList,
					nssffactory.SupportedNssaiInPlmn{SupportedSnssaiList: list})
			}
			r := &adapter.Recorder{}
			require.NoError(t, adapter.NSSFAdapter{}.Apply(&global.Global{Snssais: []models.Snssai{wanted}},
				&nssffactory.Config{Configuration: c}, r))
			assert.Equal(t, tc.missing, len(r.NotApplied) == 1)
			assert.Empty(t, r.Changes, "NSSF-specific slice references are never guessed")
		})
	}
}
