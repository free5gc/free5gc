package generator

import (
	"fmt"
	"slices"
	"sort"

	"github.com/free5gc/openapi/models"
)

// checkUserPlane checks that SMF reaches the UPF block where the UPF listens.
// These addresses are written in both blocks and no global field covers them,
// so a typo in one would otherwise give a core whose PFCP or N3 path fails at
// run time. It needs both blocks; SMF may list more UPF nodes than the input
// has UPF blocks, so only the node with the UPF's nodeID is checked.
func (in *Input) checkUserPlane() []error {
	if in.SMF == nil || in.SMF.Configuration == nil || in.UPF == nil || in.UPF.Pfcp == nil {
		return nil
	}
	upf := in.UPF
	nodes := in.SMF.Configuration.UserPlaneInformation.UPNodes

	var names, ids []string
	for name, n := range nodes {
		if n != nil && n.Type == "UPF" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var match string
	for _, name := range names {
		ids = append(ids, nodes[name].NodeID)
		if nodes[name].NodeID == upf.Pfcp.NodeID && match == "" {
			match = name
		}
	}
	if match == "" {
		return []error{fmt.Errorf("smf: no UPF node in userplaneInformation has upf pfcp.nodeID %s (smf UPF nodeIDs %v)",
			upf.Pfcp.NodeID, ids)}
	}

	node := nodes[match]
	var errs []error
	if node.Addr != upf.Pfcp.Addr {
		errs = append(errs, fmt.Errorf("smf: upNodes.%s.addr %s does not match upf pfcp.addr %s",
			match, node.Addr, upf.Pfcp.Addr))
	}
	var gtpu []string
	if upf.Gtpu != nil {
		for _, itf := range upf.Gtpu.IfList {
			if itf.Type == "N3" {
				gtpu = append(gtpu, itf.Addr)
			}
		}
	}
	for i, itf := range node.InterfaceUpfInfoList {
		if itf == nil || itf.InterfaceType != models.Nrf_NFMgmt_UPInterfaceType_N3 {
			continue
		}
		for _, ep := range itf.Endpoints {
			if !slices.Contains(gtpu, ep) {
				errs = append(errs, fmt.Errorf("smf: upNodes.%s.interfaces[%d] N3 endpoint %s is not an N3 address in upf gtpu.ifList %v",
					match, i, ep, gtpu))
			}
		}
	}
	return errs
}
