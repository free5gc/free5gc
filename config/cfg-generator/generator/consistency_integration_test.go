package generator_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"

	amffactory "github.com/free5gc/amf/pkg/factory"
	ausffactory "github.com/free5gc/ausf/pkg/factory"
	bsffactory "github.com/free5gc/bsf/pkg/factory"
	chffactory "github.com/free5gc/chf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/generator"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	n3iwffactory "github.com/free5gc/n3iwf/pkg/factory"
	neffactory "github.com/free5gc/nef/pkg/factory"
	nrffactory "github.com/free5gc/nrf/pkg/factory"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	scpfactory "github.com/free5gc/scp/pkg/factory"
	smffactory "github.com/free5gc/smf/pkg/factory"
	tngffactory "github.com/free5gc/tngf/pkg/factory"
	udmfactory "github.com/free5gc/udm/pkg/factory"
	udrfactory "github.com/free5gc/udr/pkg/factory"
	webuifactory "github.com/free5gc/webconsole/backend/factory"
)

// The real config/global-config.yaml and its test overlay are generated and
// every file is read back with the NF's own ReadConfig. checkConsistency then
// compares the files with each other: it catches a value that is valid in its
// own file but no longer matches the file of the NF it talks to.

const defaultGlobalConfig = "../../global-config.yaml"

// expectation holds what is not symmetric between two files in a deployment.
// Everything else must simply be equal.
type expectation struct {
	// AMFToAN maps every AMF ngapIpList entry to the address N3IWF and TNGF
	// use to reach it (the NF side of the link).
	AMFToAN map[string]string
	// UncoveredPools lists SMF UE pools of the UPF node that have no entry in
	// the UPF's own dnnList, as "dnn cidr".
	UncoveredPools []string
	// UpfURI is the literal SCP upfUri when the UPF block has no EES address
	// to derive it from; empty when it is derived.
	UpfURI string
	// PCFOnlyDNNs are NRF registration capabilities outside the SMF topology.
	PCFOnlyDNNs []string
}

var (
	defaultExpect = expectation{
		AMFToAN:     map[string]string{"127.0.0.18": "127.0.0.18"},
		PCFOnlyDNNs: []string{"free5gc"},
	}
	// test.sh: the gNBs reach the AMF on 127.0.0.1, N3IWF/TNGF are inside the
	// UPFns network namespace and use the AMF's 10.200.200.1 address; the UPF
	// only serves the first UE pool; the overlay removes the UPF EES server,
	// so SCP keeps its own upfUri.
	testExpect = expectation{
		AMFToAN:        map[string]string{"127.0.0.1": "10.200.200.1"},
		UncoveredPools: []string{"internet 10.61.0.0/16"},
		UpfURI:         "http://127.0.0.8:8000",
		PCFOnlyDNNs:    []string{"free5gc"},
	}
)

// readAll reads every generated file with the NF's own ReadConfig. WebUI is
// nil when the run did not produce webuicfg.
func readAll(t *testing.T, dir, suffix string) outputs {
	t.Helper()
	p := func(nf string) string { return filepath.Join(dir, nf+"cfg"+suffix+".yaml") }
	var (
		o   outputs
		err error
	)
	o.UPF, err = upffactory.ReadConfig(p("upf"))
	require.NoError(t, err, "upf")
	o.NRF, err = nrffactory.ReadConfig(p("nrf"))
	require.NoError(t, err, "nrf")
	o.AMF, err = amffactory.ReadConfig(p("amf"))
	require.NoError(t, err, "amf")
	o.SMF, err = smffactory.ReadConfig(p("smf"))
	require.NoError(t, err, "smf")
	o.UDR, err = udrfactory.ReadConfig(p("udr"))
	require.NoError(t, err, "udr")
	o.PCF, err = pcffactory.ReadConfig(p("pcf"))
	require.NoError(t, err, "pcf")
	o.UDM, err = udmfactory.ReadConfig(p("udm"))
	require.NoError(t, err, "udm")
	o.NSSF, err = nssffactory.ReadConfig(p("nssf"))
	require.NoError(t, err, "nssf")
	o.AUSF, err = ausffactory.ReadConfig(p("ausf"))
	require.NoError(t, err, "ausf")
	o.CHF, err = chffactory.ReadConfig(p("chf"))
	require.NoError(t, err, "chf")
	o.NEF, err = neffactory.ReadConfig(p("nef"))
	require.NoError(t, err, "nef")
	o.SCP, err = scpfactory.ReadConfig(p("scp"))
	require.NoError(t, err, "scp")
	o.BSF, err = bsffactory.ReadConfig(p("bsf"))
	require.NoError(t, err, "bsf")
	o.N3IWF, err = n3iwffactory.ReadConfig(p("n3iwf"))
	require.NoError(t, err, "n3iwf")
	o.TNGF, err = tngffactory.ReadConfig(p("tngf"))
	require.NoError(t, err, "tngf")
	if suffix == "" {
		o.WebUI, err = webuifactory.ReadConfig(p("webui"))
		require.NoError(t, err, "webui")
	}
	return o
}

// generateDefault renders config/global-config.yaml like make generate-config.
func generateDefault(t *testing.T) outputs {
	t.Helper()
	out := t.TempDir()
	_, err := generator.Run(generator.Options{InputPath: defaultGlobalConfig, OutDir: out, Strict: true})
	require.NoError(t, err)
	return readAll(t, out, "")
}

// generateTest renders the test.sh configs: global-config.yaml with the test
// overlay, written as <nf>cfg.test.yaml.
func generateTest(t *testing.T) outputs {
	t.Helper()
	out := t.TempDir()
	_, err := generator.Run(generator.Options{
		InputPath: defaultGlobalConfig, OverlayPath: testOverlay, Suffix: ".test", OutDir: out, Strict: true,
	})
	require.NoError(t, err)
	return readAll(t, out, ".test")
}

// problems collects the messages of one checkConsistency run.
type problems []string

func (p *problems) addf(format string, args ...any) { *p = append(*p, fmt.Sprintf(format, args...)) }

// eqSet reports when two lists differ as sets.
func (p *problems) eqSet(what string, got, want []string) {
	g, w := uniqSorted(got), uniqSorted(want)
	if strings.Join(g, "|") != strings.Join(w, "|") {
		p.addf("%s: %v does not match %v", what, g, w)
	}
}

func uniqSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func snssaiKey(sst int32, sd string) string { return fmt.Sprintf("sst=%d sd=%s", sst, sd) }

// sbiURI is how an SBI client reaches an NF, as SCPAdapter derives it:
// the binding address unless it is empty, 0.0.0.0 or ::, else the register
// address; port 8000 when unset.
func sbiURI(scheme, register, binding string, port int) string {
	host := binding
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = register
	}
	if port == 0 {
		port = 8000
	}
	return fmt.Sprintf("%s://%s:%d", scheme, host, port)
}

// checkConsistency compares the generated files of one deployment.
func checkConsistency(o outputs, exp expectation) problems {
	var p problems
	checkNgap(&p, o, exp)
	checkUserPlane(&p, o, exp)
	checkNrfURIs(&p, o)
	checkSCPURIs(&p, o, exp)
	checkSlicesAndDnns(&p, o, exp)
	checkPLMN(&p, o)
	return p
}

// AMF ngapIpList <-> N3IWF / TNGF amfSCTPAddresses.
func checkNgap(p *problems, o outputs, exp expectation) {
	amf := o.AMF.Configuration
	var want []string
	for _, ip := range amf.NgapIpList {
		an, ok := exp.AMFToAN[ip]
		if !ok {
			p.addf("amf ngapIpList %s has no expected N3IWF/TNGF address", ip)
			continue
		}
		want = append(want, an)
	}
	wantPort := amf.NgapPort
	if wantPort == 0 {
		wantPort = 38412
	}
	for _, a := range o.N3IWF.Configuration.AMFSCTPAddresses {
		p.eqSet("n3iwf amfSCTPAddresses vs amf ngapIpList", a.IPAddresses, want)
		if port := a.Port; port != 0 && port != wantPort {
			p.addf("n3iwf amfSCTPAddresses port %d does not match amf ngapPort %d", port, wantPort)
		}
	}
	for _, a := range o.TNGF.Configuration.AMFSCTPAddresses {
		p.eqSet("tngf AMFSCTPAddresses vs amf ngapIpList", a.IPAddresses, want)
		if port := a.Port; port != 0 && port != wantPort {
			p.addf("tngf AMFSCTPAddresses port %d does not match amf ngapPort %d", port, wantPort)
		}
	}
}

// SMF upNodes <-> UPF pfcp, gtpu and dnnList.
func checkUserPlane(p *problems, o outputs, exp expectation) {
	upf := o.UPF
	var node *smffactory.UPNode
	for name, n := range o.SMF.Configuration.UserPlaneInformation.UPNodes {
		if n.Type != "UPF" {
			continue
		}
		if node != nil {
			p.addf("smf has more than one UPF node (%s), the check covers one UPF", name)
			return
		}
		node = n
	}
	if node == nil {
		p.addf("smf has no UPF node")
		return
	}
	if node.NodeID != upf.Pfcp.NodeID {
		p.addf("smf UPF node nodeID %s does not match upf pfcp.nodeID %s", node.NodeID, upf.Pfcp.NodeID)
	}
	if node.Addr != upf.Pfcp.Addr {
		p.addf("smf UPF node addr %s does not match upf pfcp.addr %s", node.Addr, upf.Pfcp.Addr)
	}

	var n3, gtpu []string
	for _, itf := range node.InterfaceUpfInfoList {
		if itf.InterfaceType == models.Nrf_NFMgmt_UPInterfaceType_N3 {
			n3 = append(n3, itf.Endpoints...)
		}
	}
	for _, itf := range upf.Gtpu.IfList {
		if itf.Type == "N3" {
			gtpu = append(gtpu, itf.Addr)
		}
	}
	p.eqSet("smf UPF N3 endpoints vs upf gtpu.ifList N3 addr", n3, gtpu)

	smfPools := map[string]bool{}
	for _, s := range node.SNssaiInfos {
		for _, d := range s.DnnUpfInfoList {
			for _, pool := range d.Pools {
				smfPools[d.Dnn+" "+pool.Cidr] = true
			}
		}
	}
	upfPools := map[string]bool{}
	for _, d := range upf.DnnList {
		upfPools[d.Dnn+" "+d.Cidr] = true
	}
	uncovered := map[string]bool{}
	for _, u := range exp.UncoveredPools {
		uncovered[u] = true
	}
	for k := range smfPools {
		switch {
		case uncovered[k] && upfPools[k]:
			p.addf("smf pool %q is expected without a upf dnnList entry but has one", k)
		case !uncovered[k] && !upfPools[k]:
			p.addf("smf pool %q has no upf dnnList entry", k)
		}
	}
	for k := range upfPools {
		if !smfPools[k] {
			p.addf("upf dnnList entry %q is not an smf UPF pool", k)
		}
	}
	for k := range uncovered {
		if !smfPools[k] {
			p.addf("expected uncovered pool %q is not an smf pool", k)
		}
	}
}

// NrfUri of every SBI client <-> the NRF's own SBI.
func checkNrfURIs(p *problems, o outputs) {
	s := o.NRF.Configuration.Sbi
	want := sbiURI(fmt.Sprint(s.Scheme), s.RegisterIPv4, s.BindingIPv4, s.Port)
	for nf, got := range map[string]string{
		"amf": o.AMF.Configuration.NrfUri, "smf": o.SMF.Configuration.NrfUri,
		"udr": o.UDR.Configuration.NrfUri, "pcf": o.PCF.Configuration.NrfUri,
		"udm": o.UDM.Configuration.NrfUri, "nssf": o.NSSF.Configuration.NrfUri,
		"ausf": o.AUSF.Configuration.NrfUri, "chf": o.CHF.Configuration.NrfUri,
		"bsf": o.BSF.Configuration.NrfUri, "nef": o.NEF.Configuration.NrfUri,
		"scp": o.SCP.Configuration.NrfUri,
	} {
		if got != want {
			p.addf("%s nrfUri %s does not match the NRF's own SBI %s", nf, got, want)
		}
	}
	if o.WebUI != nil && o.WebUI.Configuration.NrfUri != want {
		p.addf("webui nrfUri %s does not match the NRF's own SBI %s", o.WebUI.Configuration.NrfUri, want)
	}
}

// SCP's NF URIs <-> each NF's SBI (see SCPAdapter).
func checkSCPURIs(p *problems, o outputs, exp expectation) {
	sc := o.SCP.Configuration
	a, au, ch := o.AMF.Configuration.Sbi, o.AUSF.Configuration.Sbi, o.CHF.Configuration.Sbi
	ne, ns, pc := o.NEF.Configuration.Sbi, o.NSSF.Configuration.Sbi, o.PCF.Configuration.Sbi
	sm, um, ur := o.SMF.Configuration.Sbi, o.UDM.Configuration.Sbi, o.UDR.Configuration.Sbi
	for _, c := range []struct{ nf, got, want string }{
		{"amf", sc.AmfUri, sbiURI(fmt.Sprint(a.Scheme), a.RegisterIPv4, a.BindingIPv4, a.Port)},
		{"ausf", sc.AusfUri, sbiURI(fmt.Sprint(au.Scheme), au.RegisterIPv4, au.BindingIPv4, au.Port)},
		{"chf", sc.ChfUri, sbiURI(fmt.Sprint(ch.Scheme), ch.RegisterIPv4, ch.BindingIPv4, ch.Port)},
		{"nef", sc.NefUri, sbiURI(fmt.Sprint(ne.Scheme), ne.RegisterIPv4, ne.BindingIPv4, ne.Port)},
		{"nssf", sc.NssfUri, sbiURI(fmt.Sprint(ns.Scheme), ns.RegisterIPv4, ns.BindingIPv4, ns.Port)},
		{"pcf", sc.PcfUri, sbiURI(fmt.Sprint(pc.Scheme), pc.RegisterIPv4, pc.BindingIPv4, pc.Port)},
		{"smf", sc.SmfUri, sbiURI(fmt.Sprint(sm.Scheme), sm.RegisterIPv4, sm.BindingIPv4, sm.Port)},
		{"udm", sc.UdmUri, sbiURI(fmt.Sprint(um.Scheme), um.RegisterIPv4, um.BindingIPv4, um.Port)},
		{"udr", sc.UdrUri, sbiURI(fmt.Sprint(ur.Scheme), ur.RegisterIPv4, ur.BindingIPv4, ur.Port)},
	} {
		if c.got != c.want {
			p.addf("scp %sUri %s does not match the %s SBI %s", c.nf, c.got, strings.ToUpper(c.nf), c.want)
		}
	}
	wantUpf := exp.UpfURI
	if ees := o.UPF.EES; wantUpf == "" && ees != nil {
		port := ees.Port
		if port == 0 {
			port = 8088
		}
		wantUpf = fmt.Sprintf("http://%s:%d", ees.IP, port)
	}
	if sc.UpfUri != wantUpf {
		p.addf("scp upfUri %s does not match %s", sc.UpfUri, wantUpf)
	}
}

// Slices (AMF is the reference) and DNNs across AMF, SMF, UPF, NSSF, N3IWF, TNGF.
func checkSlicesAndDnns(p *problems, o outputs, exp expectation) {
	amf := o.AMF.Configuration
	var want []string
	for _, s := range amf.PlmnSupportList[0].SNssaiList {
		want = append(want, snssaiKey(s.Sst, s.Sd))
	}

	var smfSlices []string
	smfDnns := map[string]bool{}
	for _, info := range o.SMF.Configuration.SNssaiInfo {
		smfSlices = append(smfSlices, snssaiKey(info.SNssai.Sst, info.SNssai.Sd))
		for _, d := range info.DnnInfos {
			smfDnns[d.Dnn] = true
		}
	}
	p.eqSet("smf snssaiInfos vs amf plmnSupportList slices", smfSlices, want)

	for name, n := range o.SMF.Configuration.UserPlaneInformation.UPNodes {
		if n.Type != "UPF" {
			continue
		}
		var nodeSlices []string
		for _, s := range n.SNssaiInfos {
			nodeSlices = append(nodeSlices, snssaiKey(s.SNssai.Sst, s.SNssai.Sd))
			for _, d := range s.DnnUpfInfoList {
				if !smfDnns[d.Dnn] {
					p.addf("smf node %s serves dnn %s that smf snssaiInfos does not list", name, d.Dnn)
				}
			}
		}
		p.eqSet("smf node "+name+" sNssaiUpfInfos vs amf plmnSupportList slices", nodeSlices, want)
	}

	home := amf.PlmnSupportList[0].PlmnId
	nssfHas := map[string]bool{}
	for _, in := range o.NSSF.Configuration.SupportedNssaiInPlmnList {
		if in.PlmnId != nil && *in.PlmnId == *home {
			for _, s := range in.SupportedSnssaiList {
				nssfHas[snssaiKey(s.Sst, s.Sd)] = true
			}
		}
	}
	nsiHas := map[string]bool{}
	for _, n := range o.NSSF.Configuration.NsiList {
		nsiHas[snssaiKey(n.Snssai.Sst, n.Snssai.Sd)] = true
	}
	for _, k := range want {
		if !nssfHas[k] {
			p.addf("nssf supportedNssaiInPlmnList for the home PLMN lacks the amf slice %s", k)
		}
		if !nsiHas[k] {
			p.addf("nssf nsiList lacks the amf slice %s", k)
		}
	}

	var n3iwfSlices, tngfSlices []string
	for _, ta := range o.N3IWF.Configuration.N3IWFInfo.SupportedTAList {
		for _, bp := range ta.BroadcastPLMNList {
			for _, s := range bp.TAISliceSupportList {
				n3iwfSlices = append(n3iwfSlices, snssaiKey(s.SNSSAI.SST, s.SNSSAI.SD))
			}
		}
	}
	for _, ta := range o.TNGF.Configuration.TNGFInfo.SupportedTAList {
		for _, bp := range ta.BroadcastPLMNList {
			for _, s := range bp.TAISliceSupportList {
				sst, err := strconv.ParseInt(s.SNSSAI.SST, 16, 32)
				if err != nil {
					p.addf("tngf slice sst %q is not hex", s.SNSSAI.SST)
					continue
				}
				tngfSlices = append(tngfSlices, snssaiKey(int32(sst), s.SNSSAI.SD))
			}
		}
	}
	p.eqSet("n3iwf taiSliceSupportList vs amf plmnSupportList slices", n3iwfSlices, want)
	p.eqSet("tngf TAISliceSupportList vs amf plmnSupportList slices", tngfSlices, want)

	// Every DNN a NF advertises must be served by the SMF.
	for _, dnn := range amf.SupportDnnList {
		if !smfDnns[dnn] {
			p.addf("amf supportDnnList %s is not served by smf snssaiInfos", dnn)
		}
	}
	for _, d := range o.UPF.DnnList {
		if !smfDnns[d.Dnn] {
			p.addf("upf dnnList %s is not served by smf snssaiInfos", d.Dnn)
		}
	}
	for _, dnn := range o.PCF.Configuration.DnnList {
		if !smfDnns[dnn] && !slices.Contains(exp.PCFOnlyDNNs, dnn) {
			p.addf("pcf dnnList %s is not served by smf snssaiInfos", dnn)
		}
	}

	// N3IWF / TNGF TACs must be TACs of the AMF.
	amfTacs := map[string]bool{}
	for _, tai := range amf.SupportTAIList {
		amfTacs[tai.Tac] = true
	}
	for _, ta := range o.N3IWF.Configuration.N3IWFInfo.SupportedTAList {
		if !amfTacs[ta.TAC] {
			p.addf("n3iwf tac %s is not an amf supportTaiList tac", ta.TAC)
		}
	}
	for _, ta := range o.TNGF.Configuration.TNGFInfo.SupportedTAList {
		if !amfTacs[ta.TAC] {
			p.addf("tngf tac %s is not an amf supportTaiList tac", ta.TAC)
		}
	}
}

// The home PLMN (AMF's first plmnSupportList entry) in every NF.
func checkPLMN(p *problems, o outputs) {
	amf := o.AMF.Configuration
	home := *amf.PlmnSupportList[0].PlmnId
	same := func(what, mcc, mnc string) {
		if mcc != home.Mcc || mnc != home.Mnc {
			p.addf("%s plmn %s/%s does not match the home plmn %s/%s", what, mcc, mnc, home.Mcc, home.Mnc)
		}
	}
	for _, g := range amf.ServedGumaiList {
		same("amf servedGuamiList", g.PlmnId.Mcc, g.PlmnId.Mnc)
	}
	for _, tai := range amf.SupportTAIList {
		same("amf supportTaiList", tai.PlmnId.Mcc, tai.PlmnId.Mnc)
	}
	for _, pl := range amf.PlmnSupportList {
		same("amf plmnSupportList", pl.PlmnId.Mcc, pl.PlmnId.Mnc)
	}
	for _, pl := range o.SMF.Configuration.PLMNList {
		same("smf plmnList", pl.Mcc, pl.Mnc)
	}
	same("ausf plmnSupportList[0]", o.AUSF.Configuration.PlmnSupportList[0].Mcc, o.AUSF.Configuration.PlmnSupportList[0].Mnc)
	same("nrf defaultPlmnId", o.NRF.Configuration.DefaultPlmnId.Mcc, o.NRF.Configuration.DefaultPlmnId.Mnc)
	for _, pl := range o.BSF.Configuration.PlmnList {
		same("bsf plmnList", pl.Mcc, pl.Mnc)
	}
	same("nssf supportedPlmnList[0]", o.NSSF.Configuration.SupportedPlmnList[0].Mcc, o.NSSF.Configuration.SupportedPlmnList[0].Mnc)
	n3 := o.N3IWF.Configuration.N3IWFInfo
	same("n3iwf globalN3IWFID", n3.GlobalN3IWFID.PLMNID.Mcc, n3.GlobalN3IWFID.PLMNID.Mnc)
	for _, ta := range n3.SupportedTAList {
		for _, bp := range ta.BroadcastPLMNList {
			same("n3iwf broadcastPlmnList", bp.PLMNID.Mcc, bp.PLMNID.Mnc)
		}
	}
	tg := o.TNGF.Configuration.TNGFInfo
	same("tngf globalTNGFID", tg.GlobalTNGFID.PLMNID.Mcc, tg.GlobalTNGFID.PLMNID.Mnc)
	for _, ta := range tg.SupportedTAList {
		for _, bp := range ta.BroadcastPLMNList {
			same("tngf broadcastPlmnList", bp.PLMNID.Mcc, bp.PLMNID.Mnc)
		}
	}
}

// The expected values are written out so that a wrong pair of files that
// still match each other (both moved) is also noticed.
func TestIntegrationConsistencyDefault(t *testing.T) {
	o := generateDefault(t)
	assert.Empty(t, checkConsistency(o, defaultExpect))
	assert.Equal(t, []string{"free5gc", "internet"}, o.PCF.GetDnnList())

	assert.Equal(t, []string{"127.0.0.18"}, o.AMF.Configuration.NgapIpList)
	assert.Equal(t, "127.0.0.8", o.UPF.Pfcp.Addr)
	assert.Equal(t, "127.0.0.8", o.UPF.Pfcp.NodeID)
	assert.Equal(t, "127.0.0.8", o.UPF.Gtpu.IfList[0].Addr)
	assert.Equal(t, "http://127.0.0.8:8088", o.SCP.Configuration.UpfUri)
	assert.Equal(t, "http://127.0.0.10:8000", o.AMF.Configuration.NrfUri)
	require.NotNil(t, o.WebUI)
}

func TestIntegrationConsistencyTestOverlay(t *testing.T) {
	o := generateTest(t)
	assert.Empty(t, checkConsistency(o, testExpect))
	assert.Equal(t, []string{"free5gc", "internet"}, o.PCF.GetDnnList())

	assert.Equal(t, []string{"127.0.0.1"}, o.AMF.Configuration.NgapIpList)
	assert.Equal(t, "10.200.200.1", o.N3IWF.Configuration.AMFSCTPAddresses[0].IPAddresses[0])
	assert.Equal(t, "10.200.200.101", o.UPF.Pfcp.Addr)
	assert.Equal(t, "10.200.200.102", o.UPF.Gtpu.IfList[0].Addr)
	assert.Equal(t, "http://127.0.0.8:8000", o.SCP.Configuration.UpfUri)
	assert.Nil(t, o.WebUI)
}

// Breaking one side of a pair must be reported, by the check of that pair.
func TestIntegrationConsistencyDetectsMismatch(t *testing.T) {
	sets := []struct {
		name     string
		generate func(*testing.T) outputs
		exp      expectation
	}{
		{"default", generateDefault, defaultExpect},
		{"test overlay", generateTest, testExpect},
	}
	mutations := []struct {
		name string
		do   func(o *outputs)
		want string
	}{
		{"only the UPF pfcp addr", func(o *outputs) { o.UPF.Pfcp.Addr = "192.0.2.50" },
			"smf UPF node addr"},
		{"only the UPF pfcp nodeID", func(o *outputs) { o.UPF.Pfcp.NodeID = "192.0.2.50" },
			"smf UPF node nodeID"},
		{"only the SMF UPF node addr", func(o *outputs) {
			o.SMF.Configuration.UserPlaneInformation.UPNodes["UPF"].Addr = "192.0.2.50"
		}, "smf UPF node addr"},
		{"only the SMF N3 endpoint", func(o *outputs) {
			o.SMF.Configuration.UserPlaneInformation.UPNodes["UPF"].InterfaceUpfInfoList[0].Endpoints = []string{"192.0.2.50"}
		}, "smf UPF N3 endpoints"},
		{"only the UPF gtpu address", func(o *outputs) { o.UPF.Gtpu.IfList[0].Addr = "192.0.2.50" },
			"smf UPF N3 endpoints"},
		{"only an SMF UE pool", func(o *outputs) {
			o.SMF.Configuration.UserPlaneInformation.UPNodes["UPF"].SNssaiInfos[0].DnnUpfInfoList[0].Pools[0].Cidr = "10.99.0.0/16"
		}, "has no upf dnnList entry"},
		{"only a UPF dnnList cidr", func(o *outputs) { o.UPF.DnnList[0].Cidr = "10.99.0.0/16" },
			"is not an smf UPF pool"},
		{"only the AMF ngapIpList", func(o *outputs) { o.AMF.Configuration.NgapIpList = []string{"192.0.2.50"} },
			"has no expected N3IWF/TNGF address"},
		{"only the N3IWF AMF address", func(o *outputs) {
			o.N3IWF.Configuration.AMFSCTPAddresses[0].IPAddresses = []string{"192.0.2.50"}
		}, "n3iwf amfSCTPAddresses"},
		{"only the TNGF AMF address", func(o *outputs) {
			o.TNGF.Configuration.AMFSCTPAddresses[0].IPAddresses = []string{"192.0.2.50"}
		}, "tngf AMFSCTPAddresses"},
		{"only the NRF port", func(o *outputs) { o.NRF.Configuration.Sbi.Port = 8001 },
			"amf nrfUri"},
		{"only the UDM nrfUri", func(o *outputs) { o.UDM.Configuration.NrfUri = "http://127.0.0.11:8000" },
			"udm nrfUri"},
		{"only the SCP smfUri", func(o *outputs) { o.SCP.Configuration.SmfUri = "http://127.0.0.99:8000" },
			"scp smfUri"},
		{"only the SCP upfUri", func(o *outputs) { o.SCP.Configuration.UpfUri = "http://127.0.0.99:8088" },
			"scp upfUri"},
		{"only the AMF slices", func(o *outputs) {
			o.AMF.Configuration.PlmnSupportList[0].SNssaiList[0].Sd = "ffffff"
		}, "smf snssaiInfos vs amf plmnSupportList slices"},
		{"only the SMF slices", func(o *outputs) {
			o.SMF.Configuration.SNssaiInfo[0].SNssai.Sd = "ffffff"
		}, "smf snssaiInfos vs amf plmnSupportList slices"},
		{"only the N3IWF slice", func(o *outputs) {
			o.N3IWF.Configuration.N3IWFInfo.SupportedTAList[0].BroadcastPLMNList[0].TAISliceSupportList[0].SNSSAI.SD = "ffffff"
		}, "n3iwf taiSliceSupportList"},
		{"only the TNGF slice", func(o *outputs) {
			o.TNGF.Configuration.TNGFInfo.SupportedTAList[0].BroadcastPLMNList[0].TAISliceSupportList[0].SNSSAI.SD = "ffffff"
		}, "tngf TAISliceSupportList"},
		{"only the NSSF slice list", func(o *outputs) {
			o.NSSF.Configuration.SupportedNssaiInPlmnList[0].SupportedSnssaiList = nil
		}, "nssf supportedNssaiInPlmnList"},
		{"only a UPF dnn name", func(o *outputs) { o.UPF.DnnList[0].Dnn = "other" },
			"upf dnnList other is not served"},
		{"only the AMF dnn", func(o *outputs) { o.AMF.Configuration.SupportDnnList = []string{"other"} },
			"amf supportDnnList other"},
		{"only the AUSF plmn", func(o *outputs) { o.AUSF.Configuration.PlmnSupportList[0].Mnc = "01" },
			"ausf plmnSupportList[0]"},
		{"only the N3IWF plmn", func(o *outputs) {
			o.N3IWF.Configuration.N3IWFInfo.GlobalN3IWFID.PLMNID.Mcc = "001"
		}, "n3iwf globalN3IWFID"},
		{"only the N3IWF tac", func(o *outputs) {
			o.N3IWF.Configuration.N3IWFInfo.SupportedTAList[0].TAC = "00ffff"
		}, "n3iwf tac"},
	}
	for _, set := range sets {
		for _, m := range mutations {
			t.Run(set.name+"/"+m.name, func(t *testing.T) {
				o := set.generate(t)
				require.Empty(t, checkConsistency(o, set.exp), "the unbroken output must pass")
				m.do(&o)
				got := checkConsistency(o, set.exp)
				require.NotEmpty(t, got, "breaking one side must be reported")
				found := false
				for _, msg := range got {
					found = found || strings.Contains(msg, m.want)
				}
				assert.True(t, found, "want a message containing %q, got %v", m.want, got)
			})
		}
	}
}
