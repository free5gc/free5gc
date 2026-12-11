package generator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"

	upffactory "github.com/free5gc/go-upf/pkg/factory"
	smffactory "github.com/free5gc/smf/pkg/factory"
)

func userPlaneInput(nodes map[string]*smffactory.UPNode, gtpu *upffactory.Gtpu) *Input {
	return &Input{
		SMF: &smffactory.Config{Configuration: &smffactory.Configuration{
			UserPlaneInformation: smffactory.UserPlaneInformation{UPNodes: nodes},
		}},
		UPF: &upffactory.Config{Pfcp: &upffactory.Pfcp{Addr: "10.0.0.1", NodeID: "upf.id"}, Gtpu: gtpu},
	}
}

func n3Node(id, addr string, endpoints ...string) *smffactory.UPNode {
	return &smffactory.UPNode{Type: "UPF", NodeID: id, Addr: addr, InterfaceUpfInfoList: []*smffactory.InterfaceUpfInfoItem{
		nil,
		{InterfaceType: models.Nrf_NFMgmt_UPInterfaceType_N9, Endpoints: []string{"192.0.2.9"}},
		{InterfaceType: models.Nrf_NFMgmt_UPInterfaceType_N3, Endpoints: endpoints},
	}}
}

func TestCheckUserPlane(t *testing.T) {
	gtpu := &upffactory.Gtpu{IfList: []upffactory.IfInfo{{Addr: "10.0.0.2", Type: "N3"}, {Addr: "10.0.0.9", Type: "N9"}}}
	cases := []struct {
		name  string
		in    *Input
		wants []string
	}{
		{name: "no SMF block", in: &Input{UPF: &upffactory.Config{Pfcp: &upffactory.Pfcp{}}}},
		{name: "no UPF block", in: &Input{SMF: &smffactory.Config{Configuration: &smffactory.Configuration{}}}},
		{
			name: "the node with the UPF nodeID matches; other UPF nodes and AN nodes are ignored",
			in: userPlaneInput(map[string]*smffactory.UPNode{
				"gNB1": {Type: "AN"}, "nil": nil,
				"UPF1": n3Node("other.id", "192.0.2.1", "192.0.2.2"),
				"UPF2": n3Node("upf.id", "10.0.0.1", "10.0.0.2"),
			}, gtpu),
		},
		{
			name:  "no node with the UPF nodeID",
			in:    userPlaneInput(map[string]*smffactory.UPNode{"B": n3Node("b.id", ""), "A": n3Node("a.id", "")}, gtpu),
			wants: []string{"smf: no UPF node in userplaneInformation has upf pfcp.nodeID upf.id (smf UPF nodeIDs [a.id b.id])"},
		},
		{
			name: "addr and an N3 endpoint differ, both reported",
			in:   userPlaneInput(map[string]*smffactory.UPNode{"UPF": n3Node("upf.id", "10.0.0.3", "10.0.0.2", "10.0.0.9")}, gtpu),
			wants: []string{
				"smf: upNodes.UPF.addr 10.0.0.3 does not match upf pfcp.addr 10.0.0.1",
				"smf: upNodes.UPF.interfaces[2] N3 endpoint 10.0.0.9 is not an N3 address in upf gtpu.ifList [10.0.0.2]",
			},
		},
		{
			name:  "UPF without gtpu",
			in:    userPlaneInput(map[string]*smffactory.UPNode{"UPF": n3Node("upf.id", "10.0.0.1", "10.0.0.2")}, nil),
			wants: []string{"N3 endpoint 10.0.0.2 is not an N3 address in upf gtpu.ifList []"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := tc.in.checkUserPlane()
			require.Len(t, errs, len(tc.wants))
			for i, want := range tc.wants {
				assert.Contains(t, errs[i].Error(), want)
			}
		})
	}
}
