package generator_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v2"

	"github.com/free5gc/openapi/models"

	amffactory "github.com/free5gc/amf/pkg/factory"
	ausffactory "github.com/free5gc/ausf/pkg/factory"
	bsffactory "github.com/free5gc/bsf/pkg/factory"
	chffactory "github.com/free5gc/chf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/generator"
	"github.com/free5gc/config/cfg-generator/internal/testfixture"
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

// allFiles are the outputs for the sample NF blocks, in run.sh start order.
var allFiles = []string{
	"upfcfg.yaml", "nrfcfg.yaml", "amfcfg.yaml", "smfcfg.yaml", "udrcfg.yaml",
	"pcfcfg.yaml", "udmcfg.yaml", "nssfcfg.yaml", "ausfcfg.yaml", "chfcfg.yaml",
	"nefcfg.yaml", "scpcfg.yaml", "bsfcfg.yaml", "n3iwfcfg.yaml", "tngfcfg.yaml",
	"webuicfg.yaml",
}

// fullGlobalAll sets every global field. nrf matches the sample NRF SBI
// (127.0.0.10:8000) so the NRF consistency check passes; sbiScheme and the
// nrf scheme switch to https together.
const fullGlobalAll = `global:
  plmn: {mcc: 001, mnc: 01}
  tac: 00ABCD
  snssaiList: # not used by the sample NSSF's demo slices, see TestIntegrationSliceOverrideReachesNSSF
    - {sst: 1, sd: 0000AA}
    - {sst: 2, sd: 0000BB}
  dnnList: [ims]
  nrf: {scheme: https, host: 127.0.0.10, port: 8000}
  sbiScheme: https
  mongodb: {name: free5gc2, url: "mongodb://db.local:27017"}
  logger: {enable: false, level: debug, reportCaller: true}
  timeouts: {idle: 30s, readIdle: 45s, ping: 20s}`

func writeAllInput(t *testing.T, globalYAML string) string {
	t.Helper()
	return writeFile(t, "input.yaml", globalYAML+"\n"+testfixture.NFBlocks(t))
}

// decodeFile decodes an output file the way NFs do, without running their
// Validate (which has side effects such as filling nfInstanceId).
func decodeFile[T any](t *testing.T, path string) *T {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	v := new(T)
	require.NoError(t, yaml.Unmarshal(b, v), path)
	return v
}

// sameConfig compares configs, treating nil and empty collections as equal
// and skipping the embedded sync.RWMutex.
func sameConfig(t *testing.T, name string, want, got any) {
	t.Helper()
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty(), cmpopts.IgnoreTypes(sync.RWMutex{})); diff != "" {
		t.Errorf("%s differs (-want +got):\n%s", name, diff)
	}
}

// requireAcceptedByNFs loads every output with the NF's own ReadConfig.
func requireAcceptedByNFs(t *testing.T, dir string) {
	t.Helper()
	p := func(f string) string { return filepath.Join(dir, f) }
	loaders := map[string]func(string) error{
		"upfcfg.yaml":   func(f string) error { _, err := upffactory.ReadConfig(f); return err },
		"nrfcfg.yaml":   func(f string) error { _, err := nrffactory.ReadConfig(f); return err },
		"amfcfg.yaml":   func(f string) error { _, err := amffactory.ReadConfig(f); return err },
		"smfcfg.yaml":   func(f string) error { _, err := smffactory.ReadConfig(f); return err },
		"udrcfg.yaml":   func(f string) error { _, err := udrfactory.ReadConfig(f); return err },
		"pcfcfg.yaml":   func(f string) error { _, err := pcffactory.ReadConfig(f); return err },
		"udmcfg.yaml":   func(f string) error { _, err := udmfactory.ReadConfig(f); return err },
		"nssfcfg.yaml":  func(f string) error { _, err := nssffactory.ReadConfig(f); return err },
		"ausfcfg.yaml":  func(f string) error { _, err := ausffactory.ReadConfig(f); return err },
		"chfcfg.yaml":   func(f string) error { _, err := chffactory.ReadConfig(f); return err },
		"nefcfg.yaml":   func(f string) error { _, err := neffactory.ReadConfig(f); return err },
		"scpcfg.yaml":   func(f string) error { _, err := scpfactory.ReadConfig(f); return err },
		"bsfcfg.yaml":   func(f string) error { _, err := bsffactory.ReadConfig(f); return err },
		"n3iwfcfg.yaml": func(f string) error { _, err := n3iwffactory.ReadConfig(f); return err },
		"tngfcfg.yaml":  func(f string) error { _, err := tngffactory.ReadConfig(f); return err },
		"webuicfg.yaml": func(f string) error { _, err := webuifactory.ReadConfig(f); return err },
	}
	require.Len(t, loaders, len(allFiles))
	for _, f := range allFiles {
		assert.NoError(t, loaders[f](p(f)), "%s must be accepted by its NF loader", f)
	}
}

// outputs decodes every output file.
type outputs struct {
	UPF   *upffactory.Config
	NRF   *nrffactory.Config
	AMF   *amffactory.Config
	SMF   *smffactory.Config
	UDR   *udrfactory.Config
	PCF   *pcffactory.Config
	UDM   *udmfactory.Config
	NSSF  *nssffactory.Config
	AUSF  *ausffactory.Config
	CHF   *chffactory.Config
	NEF   *neffactory.Config
	SCP   *scpfactory.Config
	BSF   *bsffactory.Config
	N3IWF *n3iwffactory.Config
	TNGF  *tngffactory.Config
	WebUI *webuifactory.Config
}

func decodeAll(t *testing.T, dir string) outputs {
	t.Helper()
	p := func(f string) string { return filepath.Join(dir, f) }
	return outputs{
		UPF:   decodeFile[upffactory.Config](t, p("upfcfg.yaml")),
		NRF:   decodeFile[nrffactory.Config](t, p("nrfcfg.yaml")),
		AMF:   decodeFile[amffactory.Config](t, p("amfcfg.yaml")),
		SMF:   decodeFile[smffactory.Config](t, p("smfcfg.yaml")),
		UDR:   decodeFile[udrfactory.Config](t, p("udrcfg.yaml")),
		PCF:   decodeFile[pcffactory.Config](t, p("pcfcfg.yaml")),
		UDM:   decodeFile[udmfactory.Config](t, p("udmcfg.yaml")),
		NSSF:  decodeFile[nssffactory.Config](t, p("nssfcfg.yaml")),
		AUSF:  decodeFile[ausffactory.Config](t, p("ausfcfg.yaml")),
		CHF:   decodeFile[chffactory.Config](t, p("chfcfg.yaml")),
		NEF:   decodeFile[neffactory.Config](t, p("nefcfg.yaml")),
		SCP:   decodeFile[scpfactory.Config](t, p("scpcfg.yaml")),
		BSF:   decodeFile[bsffactory.Config](t, p("bsfcfg.yaml")),
		N3IWF: decodeFile[n3iwffactory.Config](t, p("n3iwfcfg.yaml")),
		TNGF:  decodeFile[tngffactory.Config](t, p("tngfcfg.yaml")),
		WebUI: decodeFile[webuifactory.Config](t, p("webuicfg.yaml")),
	}
}

// compareAll compares every NF of want (an Input) with got.
func compareAll(t *testing.T, want *generator.Input, got outputs) {
	t.Helper()
	sameConfig(t, "upf", want.UPF, got.UPF)
	sameConfig(t, "nrf", want.NRF, got.NRF)
	sameConfig(t, "amf", want.AMF, got.AMF)
	sameConfig(t, "smf", want.SMF, got.SMF)
	sameConfig(t, "udr", want.UDR, got.UDR)
	sameConfig(t, "pcf", want.PCF, got.PCF)
	sameConfig(t, "udm", want.UDM, got.UDM)
	sameConfig(t, "nssf", want.NSSF, got.NSSF)
	sameConfig(t, "ausf", want.AUSF, got.AUSF)
	sameConfig(t, "chf", want.CHF, got.CHF)
	sameConfig(t, "nef", want.NEF, got.NEF)
	sameConfig(t, "scp", want.SCP, got.SCP)
	sameConfig(t, "bsf", want.BSF, got.BSF)
	sameConfig(t, "n3iwf", want.N3IWF, got.N3IWF)
	sameConfig(t, "tngf", want.TNGF, got.TNGF)
	sameConfig(t, "webui", want.WebUI, got.WebUI)
}

func TestIntegrationAllNFsWithoutGlobal(t *testing.T) {
	out := t.TempDir()
	res, err := run(t, writeAllInput(t, ""), out)
	require.NoError(t, err)

	assert.Equal(t, allFiles, res.Files)
	// Without a global block only the derived values change: nrfCertPem from
	// the NRF block (the sample NF blocks omit it) and SCP's URIs.
	var changed []string
	for _, c := range res.Changes {
		changed = append(changed, string(c.NF)+":"+c.Path)
	}
	assert.Equal(t, []string{
		"amf:nrfCertPem", "smf:nrfCertPem", "udr:nrfCertPem", "pcf:nrfCertPem", "udm:nrfCertPem",
		"nssf:nrfCertPem", "ausf:nrfCertPem", "chf:nrfCertPem", "nef:nrfCertPem",
		"scp:amfUri", "scp:ausfUri", "scp:chfUri", "scp:nefUri", "scp:nssfUri",
		"scp:pcfUri", "scp:smfUri", "scp:udmUri", "scp:udrUri", "scp:upfUri", "scp:nrfCertPem",
		"webui:nrfCertPem",
	}, changed)
	assert.Empty(t, res.NotApplied)

	requireAcceptedByNFs(t, out)

	orig, err := generator.Load(writeAllInput(t, ""))
	require.NoError(t, err)
	sc := orig.SCP.Configuration
	sc.AmfUri, sc.AusfUri, sc.ChfUri = "http://127.0.0.18:8000", "http://127.0.0.9:8000", "http://127.0.0.113:8000"
	sc.NefUri, sc.NssfUri, sc.PcfUri = "http://127.0.0.5:8000", "http://127.0.0.31:8000", "http://127.0.0.7:8000"
	sc.SmfUri, sc.UdmUri, sc.UdrUri = "http://127.0.0.2:8000", "http://127.0.0.3:8000", "http://127.0.0.4:8000"
	sc.UpfUri = "http://127.0.0.8:8088"
	pem := "cert/nrf.pem"
	orig.AMF.Configuration.NrfCertPem, orig.SMF.Configuration.NrfCertPem = pem, pem
	orig.UDR.Configuration.NrfCertPem, orig.PCF.Configuration.NrfCertPem = pem, pem
	orig.UDM.Configuration.NrfCertPem, orig.NSSF.Configuration.NrfCertPem = pem, pem
	orig.AUSF.Configuration.NrfCertPem, orig.CHF.Configuration.NrfCertPem = pem, pem
	orig.NEF.Configuration.NrfCertPem, sc.NrfCertPem = pem, pem
	orig.WebUI.Configuration.NrfCertPem = pem
	compareAll(t, orig, decodeAll(t, out))
}

// TestIntegrationAllNFsFullGlobal applies every global field to every NF and compares
// the output with an expectation built by hand from the input. The
// expectation independently encodes the mapping in each adapter's doc
// comment; it does not reuse adapter code.
func TestIntegrationAllNFsFullGlobal(t *testing.T) {
	out := t.TempDir()
	res, err := run(t, writeAllInput(t, fullGlobalAll), out)
	require.NoError(t, err)
	requireAcceptedByNFs(t, out)

	assert.Empty(t, res.NotApplied)

	w, err := generator.Load(writeAllInput(t, ""))
	require.NoError(t, err)

	plmn := models.PlmnId{Mcc: "001", Mnc: "01"}
	s1, s2 := models.Snssai{Sst: 1, Sd: "0000AA"}, models.Snssai{Sst: 2, Sd: "0000BB"}
	idle, readIdle, ping := 30*time.Second, 45*time.Second, 20*time.Second
	nrfURI := "https://127.0.0.10:8000"
	certPem := "cert/nrf.pem" // derived from the sample NRF block's sbi.cert.pem
	mongoName, mongoURL := "free5gc2", "mongodb://db.local:27017"

	// UPF: dnnList names; logger.
	for i := range w.UPF.DnnList {
		w.UPF.DnnList[i].Dnn = "ims"
	}
	w.UPF.Logger.Level, w.UPF.Logger.Enable, w.UPF.Logger.ReportCaller = "debug", false, true

	// NRF: DefaultPlmnId, MongoDB fields, scheme, logger, idle. No nrfUri.
	n := w.NRF.Configuration
	n.DefaultPlmnId = plmn
	n.MongoDB.Name, n.MongoDB.Url = mongoName, mongoURL
	n.Sbi.Scheme = "https"
	n.IdleTimeout = &idle
	n.ReadIdleTimeout, n.PingTimeout = &readIdle, &ping
	w.NRF.Logger.Level, w.NRF.Logger.Enable, w.NRF.Logger.ReportCaller = "debug", false, true

	// AMF.
	a := w.AMF.Configuration
	a.ServedGumaiList[0].PlmnId.Mcc, a.ServedGumaiList[0].PlmnId.Mnc = plmn.Mcc, plmn.Mnc
	*a.SupportTAIList[0].PlmnId = plmn
	a.SupportTAIList[0].Tac = "00ABCD"
	*a.PlmnSupportList[0].PlmnId = plmn
	a.PlmnSupportList[0].SNssaiList = []models.Snssai{s1, s2}
	a.SupportDnnList = []string{"ims"}
	a.NrfUri, a.Sbi.Scheme, a.IdleTimeout = nrfURI, "https", &idle
	a.NrfCertPem = certPem
	a.ReadIdleTimeout, a.PingTimeout = &readIdle, &ping
	w.AMF.Logger.Level, w.AMF.Logger.Enable, w.AMF.Logger.ReportCaller = "debug", false, true

	// SMF.
	s := w.SMF.Configuration
	s.PLMNList[0] = smffactory.PlmnID{Mcc: plmn.Mcc, Mnc: plmn.Mnc}
	*s.SNssaiInfo[0].SNssai, *s.SNssaiInfo[1].SNssai = s1, s2
	for _, info := range s.SNssaiInfo {
		info.DnnInfos[0].Dnn = "ims"
	}
	upf := s.UserPlaneInformation.UPNodes["UPF"]
	*upf.SNssaiInfos[0].SNssai, *upf.SNssaiInfos[1].SNssai = s1, s2
	for _, info := range upf.SNssaiInfos {
		info.DnnUpfInfoList[0].Dnn = "ims"
	}
	upf.InterfaceUpfInfoList[0].NetworkInstances = []string{"ims"}
	s.NrfUri, s.Sbi.Scheme, s.IdleTimeout = nrfURI, "https", &idle
	s.NrfCertPem = certPem
	s.ReadIdleTimeout, s.PingTimeout = &readIdle, &ping
	w.SMF.Logger.Level, w.SMF.Logger.Enable, w.SMF.Logger.ReportCaller = "debug", false, true

	// UDR, PCF, CHF, BSF: nrfUri, scheme, mongodb, logger, idle.
	u := w.UDR.Configuration
	u.NrfUri, u.Sbi.Scheme, u.IdleTimeout = nrfURI, "https", &idle
	u.NrfCertPem = certPem
	u.ReadIdleTimeout, u.PingTimeout = &readIdle, &ping
	u.Mongodb.Name, u.Mongodb.Url = mongoName, mongoURL
	w.UDR.Logger.Level, w.UDR.Logger.Enable, w.UDR.Logger.ReportCaller = "debug", false, true

	pc := w.PCF.Configuration
	pc.DnnList = []string{"ims"}
	pc.NrfUri, pc.Sbi.Scheme, pc.IdleTimeout = nrfURI, "https", &idle
	pc.NrfCertPem = certPem
	pc.ReadIdleTimeout, pc.PingTimeout = &readIdle, &ping
	pc.Mongodb.Name, pc.Mongodb.Url = mongoName, mongoURL
	w.PCF.Logger.Level, w.PCF.Logger.Enable, w.PCF.Logger.ReportCaller = "debug", false, true

	ch := w.CHF.Configuration
	ch.NrfUri, ch.Sbi.Scheme, ch.IdleTimeout = nrfURI, "https", &idle
	ch.NrfCertPem = certPem
	ch.ReadIdleTimeout, ch.PingTimeout = &readIdle, &ping
	ch.Mongodb.Name, ch.Mongodb.Url = mongoName, mongoURL
	w.CHF.Logger.Level, w.CHF.Logger.Enable, w.CHF.Logger.ReportCaller = "debug", false, true

	b := w.BSF.Configuration
	b.PlmnList = []models.PlmnId{plmn}
	b.NrfUri, b.Sbi.Scheme, b.IdleTimeout = nrfURI, "https", &idle
	b.ReadIdleTimeout, b.PingTimeout = &readIdle, &ping
	b.MongoDB.Name, b.MongoDB.Url = mongoName, mongoURL
	w.BSF.Logger.Level, w.BSF.Logger.Enable, w.BSF.Logger.ReportCaller = "debug", false, true

	// UDM, NEF, SCP: nrfUri, scheme, logger, idle.
	ud := w.UDM.Configuration
	ud.NrfUri, ud.Sbi.Scheme, ud.IdleTimeout = nrfURI, "https", &idle
	ud.NrfCertPem = certPem
	ud.ReadIdleTimeout, ud.PingTimeout = &readIdle, &ping
	w.UDM.Logger.Level, w.UDM.Logger.Enable, w.UDM.Logger.ReportCaller = "debug", false, true

	ne := w.NEF.Configuration
	ne.NrfUri, ne.Sbi.Scheme, ne.IdleTimeout = nrfURI, "https", &idle
	ne.NrfCertPem = certPem
	ne.ReadIdleTimeout, ne.PingTimeout = &readIdle, &ping
	w.NEF.Logger.Level, w.NEF.Logger.Enable, w.NEF.Logger.ReportCaller = "debug", false, true

	sc := w.SCP.Configuration
	sc.NrfUri, sc.Sbi.Scheme, sc.IdleTimeout = nrfURI, "https", &idle
	sc.NrfCertPem = certPem
	// SCP URIs are derived from each NF's SBI address under sbiScheme=https;
	// UPF has no SBI and uses its EES address.
	sc.AmfUri, sc.AusfUri, sc.ChfUri = "https://127.0.0.18:8000", "https://127.0.0.9:8000", "https://127.0.0.113:8000"
	sc.NefUri, sc.NssfUri, sc.PcfUri = "https://127.0.0.5:8000", "https://127.0.0.31:8000", "https://127.0.0.7:8000"
	sc.SmfUri, sc.UdmUri, sc.UdrUri = "https://127.0.0.2:8000", "https://127.0.0.3:8000", "https://127.0.0.4:8000"
	sc.UpfUri = "http://127.0.0.8:8088"
	sc.ReadIdleTimeout, sc.PingTimeout = &readIdle, &ping
	w.SCP.Logger.Level, w.SCP.Logger.Enable, w.SCP.Logger.ReportCaller = "debug", false, true

	// AUSF: only the first PLMN; the second (123/45) is kept.
	au := w.AUSF.Configuration
	au.PlmnSupportList[0] = plmn
	au.NrfUri, au.Sbi.Scheme, au.IdleTimeout = nrfURI, "https", &idle
	au.NrfCertPem = certPem
	au.ReadIdleTimeout, au.PingTimeout = &readIdle, &ping
	w.AUSF.Logger.Level, w.AUSF.Logger.Enable, w.AUSF.Logger.ReportCaller = "debug", false, true

	// NSSF: home PLMN lists; NRF URI prefixes; AMF's sample slices
	// (010203, 112233) wherever they appear. The sample uses them only in the
	// home supported list and nsiList; TAs and roaming data use other PLMNs.
	ns := w.NSSF.Configuration
	remap := func(s *models.Snssai) {
		switch *s {
		case models.Snssai{Sst: 1, Sd: "010203"}:
			*s = s1
		case models.Snssai{Sst: 1, Sd: "112233"}:
			*s = s2
		}
	}
	for i := range ns.SupportedNssaiInPlmnList {
		for j := range ns.SupportedNssaiInPlmnList[i].SupportedSnssaiList {
			remap(&ns.SupportedNssaiInPlmnList[i].SupportedSnssaiList[j])
		}
	}
	for i := range ns.NsiList {
		remap(ns.NsiList[i].Snssai)
	}
	for i := range ns.SupportedPlmnList {
		ns.SupportedPlmnList[i] = plmn
	}
	for i := range ns.SupportedNssaiInPlmnList {
		*ns.SupportedNssaiInPlmnList[i].PlmnId = plmn
	}
	const oldNrf = "http://127.0.0.10:8000"
	for i := range ns.NsiList {
		for j := range ns.NsiList[i].NsiInformationList {
			info := &ns.NsiList[i].NsiInformationList[j]
			if len(info.NrfId) >= len(oldNrf) && info.NrfId[:len(oldNrf)] == oldNrf {
				info.NrfId = nrfURI + info.NrfId[len(oldNrf):]
			}
		}
	}
	for i := range ns.AmfSetList {
		set := &ns.AmfSetList[i]
		if len(set.NrfAmfSet) >= len(oldNrf) && set.NrfAmfSet[:len(oldNrf)] == oldNrf {
			set.NrfAmfSet = nrfURI + set.NrfAmfSet[len(oldNrf):]
		}
	}
	ns.NrfUri, ns.Sbi.Scheme, ns.IdleTimeout = nrfURI, models.UriScheme("https"), &idle
	ns.NrfCertPem = certPem
	ns.ReadIdleTimeout, ns.PingTimeout = &readIdle, &ping
	w.NSSF.Logger.Level, w.NSSF.Logger.Enable, w.NSSF.Logger.ReportCaller = "debug", false, true

	// N3IWF: PLMN, TAC, S-NSSAI (SST as int), logger, idle.
	ni := w.N3IWF.Configuration
	*ni.N3IWFInfo.GlobalN3IWFID.PLMNID = n3iwffactory.PLMNID{Mcc: plmn.Mcc, Mnc: plmn.Mnc}
	for i := range ni.N3IWFInfo.SupportedTAList {
		ta := &ni.N3IWFInfo.SupportedTAList[i]
		ta.TAC = "00ABCD"
		for j := range ta.BroadcastPLMNList {
			bp := &ta.BroadcastPLMNList[j]
			*bp.PLMNID = n3iwffactory.PLMNID{Mcc: plmn.Mcc, Mnc: plmn.Mnc}
			bp.TAISliceSupportList[0].SNSSAI = n3iwffactory.SNSSAIItem{SST: 1, SD: "0000AA"}
			bp.TAISliceSupportList[1].SNSSAI = n3iwffactory.SNSSAIItem{SST: 2, SD: "0000BB"}
		}
	}
	ni.IdleTimeout = &idle
	w.N3IWF.Logger.Level, w.N3IWF.Logger.Enable, w.N3IWF.Logger.ReportCaller = "debug", false, true

	// TNGF: same, SST as one hex digit.
	tg := w.TNGF.Configuration
	tg.TNGFInfo.GlobalTNGFID.PLMNID.Mcc, tg.TNGFInfo.GlobalTNGFID.PLMNID.Mnc = plmn.Mcc, plmn.Mnc
	for i := range tg.TNGFInfo.SupportedTAList {
		ta := &tg.TNGFInfo.SupportedTAList[i]
		ta.TAC = "00ABCD"
		for j := range ta.BroadcastPLMNList {
			bp := &ta.BroadcastPLMNList[j]
			bp.PLMNID.Mcc, bp.PLMNID.Mnc = plmn.Mcc, plmn.Mnc
			bp.TAISliceSupportList[0].SNSSAI.SST, bp.TAISliceSupportList[0].SNSSAI.SD = "1", "0000AA"
			bp.TAISliceSupportList[1].SNSSAI.SST, bp.TAISliceSupportList[1].SNSSAI.SD = "2", "0000BB"
		}
	}
	tg.IdleTimeout = &idle
	w.TNGF.Logger.Level, w.TNGF.Logger.Enable, w.TNGF.Logger.ReportCaller = "debug", false, true

	// WebUI: nrfUri, mongodb, logger; webServer.scheme is not an SBI.
	wu := w.WebUI.Configuration
	wu.NrfUri = nrfURI
	wu.NrfCertPem = certPem
	wu.Mongodb.Name, wu.Mongodb.Url = mongoName, mongoURL
	w.WebUI.Logger.Level, w.WebUI.Logger.Enable, w.WebUI.Logger.ReportCaller = "debug", false, true

	compareAll(t, w, decodeAll(t, out))

	// Spot-check the serialized text: leading zeros kept, NRF prefix kept for
	// the foreign NRF entry.
	nssf, err := os.ReadFile(filepath.Join(out, "nssfcfg.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(nssf), "nrfId: https://127.0.0.10:8000/nnrf-nfm/v1/nf-instances")
	assert.Contains(t, string(nssf), "http://localhost:8084/nnrf-nfm/v1/nf-instances", "foreign NRF kept")
	tngf, err := os.ReadFile(filepath.Join(out, "tngfcfg.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(tngf), `sst: "2"`)
}

func TestIntegrationAllNFsAdapterErrors(t *testing.T) {
	cases := []struct {
		name    string
		global  string
		wantMsg []string
		notMsg  []string
	}{
		{
			name:    "global nrf does not match the NRF's own SBI",
			global:  "global:\n  nrf: {scheme: http, host: 10.0.0.10, port: 8000}",
			wantMsg: []string{"[adapter] nrf: global nrf http://10.0.0.10:8000 does not match the NRF's own SBI http://127.0.0.10:8000"},
		},
		{
			name:    "sbiScheme changes the NRF scheme, nrf keeps the old one",
			global:  "global:\n  sbiScheme: http\n  nrf: {scheme: http, host: 127.0.0.10, port: 8001}",
			wantMsg: []string{"[adapter] nrf:", "8001"},
		},
		{
			name:   "SST beyond one hex digit",
			global: "global:\n  snssaiList:\n    - {sst: 1, sd: \"0000AA\"}\n    - {sst: 16, sd: \"0000BB\"}",
			wantMsg: []string{
				"[adapter] tngf: global SST 16 cannot be represented by TNGF",
			},
		},
		{
			name:   "global slice collides with an NSSF demo slice that has its own NSI",
			global: "global:\n  snssaiList:\n    - {sst: 1, sd: \"000001\"}\n    - {sst: 1, sd: \"112233\"}",
			wantMsg: []string{
				"[adapter] nssf: nsiList[1] and nsiList[6] both describe S-NSSAI {1 000001} after slice mapping",
			},
		},
		{
			name:    "DNN count differs from AMF, reported once",
			global:  "global:\n  dnnList: [a, b]",
			wantMsg: []string{"[adapter] amf: global dnnList has 2 entries but amf supportDnnList has 1 distinct value(s) [internet]"},
			notMsg:  []string{"[adapter] upf:", "[adapter] smf:"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			_, err := run(t, writeAllInput(t, tc.global), out)
			require.Error(t, err)
			assert.Equal(t, 3, generator.ExitCode(err))
			for _, m := range tc.wantMsg {
				assert.Contains(t, err.Error(), m)
			}
			for _, m := range tc.notMsg {
				assert.NotContains(t, err.Error(), m)
			}
			assert.Empty(t, snapshot(t, out), "nothing written")
		})
	}
}

func TestIntegrationAllNFsMongoDBPartialOverride(t *testing.T) {
	out := t.TempDir()
	res, err := run(t, writeAllInput(t, "global:\n  mongodb: {url: \"mongodb://db:27017\"}"), out)
	require.NoError(t, err)

	got := decodeAll(t, out)
	assert.Equal(t, "mongodb://db:27017", got.NRF.Configuration.MongoDB.Url)
	assert.Equal(t, "free5gc", got.NRF.Configuration.MongoDB.Name, "name not provided, kept")
	assert.Equal(t, "mongodb://db:27017", got.UDR.Configuration.Mongodb.Url)
	assert.Equal(t, "mongodb://db:27017", got.BSF.Configuration.MongoDB.Url)

	var paths []string
	for _, c := range res.Changes {
		if c.NF == "scp" || c.Path == "nrfCertPem" {
			continue // derived values, not part of this test
		}
		paths = append(paths, string(c.NF)+":"+c.Path)
	}
	// Exactly the NFs with a database: nrf, udr, pcf, chf, bsf, webui.
	assert.ElementsMatch(t, []string{
		"nrf:mongodb.url", "udr:mongodb.url", "pcf:mongodb.url", "chf:mongodb.url", "bsf:mongodb.url",
		"webui:mongodb.url",
	}, paths)
	assert.Equal(t, "free5gc", got.WebUI.Configuration.Mongodb.Name, "name not provided, kept")
}

// fullGlobalForeignNRF is the global block of an AMF/SMF-only input: with no
// NRF block in the input, global.nrf may point anywhere. Values differ from
// the sample, including leading zeros.
const fullGlobalForeignNRF = `global:
  plmn: {mcc: 001, mnc: 01}
  tac: 00ABCD
  snssaiList:
    - {sst: 1, sd: 000001}
    - {sst: 2, sd: 000002}
  dnnList: [ims]
  nrf: {scheme: https, host: 10.0.0.10, port: 29510}
  sbiScheme: https
  logger: {level: debug}
  timeouts: {idle: 30s}`

// TestIntegrationAMFSMFForeignNRF keeps what TestIntegrationAllNFsFullGlobal
// (every field of every NF) does not cover: an input with only the AMF and
// SMF blocks and a global NRF that no NRF block backs, the exact change
// count, and the leading zeros in the file text.
func TestIntegrationAMFSMFForeignNRF(t *testing.T) {
	out := t.TempDir()
	res, err := run(t, writeInput(t, fullGlobalForeignNRF), out)
	require.NoError(t, err)
	assert.Equal(t, []string{"amfcfg.yaml", "smfcfg.yaml"}, res.Files)

	amfOut, err := amffactory.ReadConfig(filepath.Join(out, "amfcfg.yaml"))
	require.NoError(t, err, "AMF must accept the generated file")
	smfOut, err := smffactory.ReadConfig(filepath.Join(out, "smfcfg.yaml"))
	require.NoError(t, err, "SMF must accept the generated file")
	assert.Equal(t, "https://10.0.0.10:29510", amfOut.Configuration.NrfUri)
	assert.Equal(t, "https://10.0.0.10:29510", smfOut.Configuration.NrfUri)
	assert.Equal(t, "https", amfOut.Configuration.Sbi.Scheme)
	assert.EqualValues(t, "https", smfOut.Configuration.Sbi.Scheme)
	assert.Equal(t, []string{"ims"}, amfOut.Configuration.SupportDnnList)

	// AMF 15 = plmn 6 + tac 1 + snssai 3 + dnn 1 + nrf/scheme/level/idle 4.
	// SMF 17 = plmn 2 + snssai 3+3 + dnn 2+2 + networkInstance 1 + 4.
	assert.Len(t, res.Changes, 32)

	// Leading zeros survive serialization in the file itself.
	amfFile, err := os.ReadFile(filepath.Join(out, "amfcfg.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(amfFile), `mcc: "001"`)
	assert.Contains(t, string(amfFile), `mnc: "01"`)
	assert.Contains(t, string(amfFile), `sd: "000001"`)
}

func TestIntegrationValueMappingMismatchExitCode(t *testing.T) {
	out := t.TempDir()
	before := snapshot(t, out)

	// The sample has 2 distinct S-NSSAIs; 3 given.
	_, err := run(t, writeInput(t, `global:
  snssaiList:
    - {sst: 1, sd: "000001"}
    - {sst: 1, sd: "000002"}
    - {sst: 1, sd: "000003"}`), out)
	require.Error(t, err)
	assert.Equal(t, 3, generator.ExitCode(err))
	// AMF, the anchor, reports it once; SMF follows AMF.
	assert.Contains(t, err.Error(), "[adapter] amf: global snssaiList has 3 entries")
	assert.NotContains(t, err.Error(), "[adapter] smf:")
	assert.Equal(t, before, snapshot(t, out))
}

func TestIntegrationGlobalErrorsAllReported(t *testing.T) {
	_, err := run(t, writeInput(t, `global:
  tac: "1"
  dnnList: []
  sbiScheme: ftp
  logger: {level: loud}`), t.TempDir())
	require.Error(t, err)
	assert.Equal(t, 2, generator.ExitCode(err))
	for _, p := range []string{"global.tac", "global.dnnList", "global.sbiScheme", "global.logger.level"} {
		assert.Contains(t, err.Error(), p)
	}
}

// nrfCertPemFiles are the outputs whose nrfCertPem follows the NRF block.
var nrfCertPemFiles = []string{
	"amfcfg.yaml", "ausfcfg.yaml", "chfcfg.yaml", "nefcfg.yaml", "nssfcfg.yaml", "pcfcfg.yaml",
	"scpcfg.yaml", "smfcfg.yaml", "udmcfg.yaml", "udrcfg.yaml", "webuicfg.yaml",
}

// nrfCertPemOf reads configuration.nrfCertPem without depending on NF types.
func nrfCertPemOf(t *testing.T, path string) string {
	t.Helper()
	var v struct {
		Configuration struct {
			NrfCertPem string `yaml:"nrfCertPem"`
		} `yaml:"configuration"`
	}
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(b, &v), path)
	return v.Configuration.NrfCertPem
}

func TestIntegrationNrfCertPemFromNRFBlock(t *testing.T) {
	blocks := testfixture.NFBlocks(t)
	require.Equal(t, 1, strings.Count(blocks, "pem: cert/nrf.pem"), "the sample NRF cert appears once")

	t.Run("follows the NRF cert", func(t *testing.T) {
		out := t.TempDir()
		input := strings.Replace(blocks, "pem: cert/nrf.pem", "pem: cert/other-nrf.pem", 1)
		_, err := run(t, writeFile(t, "input.yaml", input), out)
		require.NoError(t, err)
		for _, f := range nrfCertPemFiles {
			assert.Equal(t, "cert/other-nrf.pem", nrfCertPemOf(t, filepath.Join(out, f)), f)
		}
	})

	t.Run("no NRF block keeps NF values", func(t *testing.T) {
		out := t.TempDir()
		res, err := run(t, writeFile(t, "input.yaml", testfixture.NFBlocks(t, "amf", "smf")), out)
		require.NoError(t, err)
		assert.Empty(t, nrfCertPemOf(t, filepath.Join(out, "amfcfg.yaml")), "the sample AMF has no nrfCertPem")
		assert.Empty(t, nrfCertPemOf(t, filepath.Join(out, "smfcfg.yaml")))
		for _, c := range res.Changes {
			assert.NotEqual(t, "nrfCertPem", c.Path, "%s changed without an NRF block", c.NF)
		}
	})

	t.Run("global nrfCertPem is rejected", func(t *testing.T) {
		_, err := run(t, writeFile(t, "input.yaml", "global:\n  nrfCertPem: cert/nrf.pem\n"+blocks), t.TempDir())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "nrfCertPem")
	})
}

// smfSlicesSwapped returns the sample NF blocks with SMF's two snssaiInfos in
// the opposite order of AMF's slices. Both entries carry the same dnnInfos, so
// the swap does not change what SMF serves.
func smfSlicesSwapped(t *testing.T) string {
	t.Helper()
	blocks := strings.ReplaceAll(testfixture.NFBlocks(t), "\r\n", "\n")
	first := "    snssaiInfos:\n      - sNssai:\n          sst: 1\n          sd: 010203\n"
	second := "      - sNssai:\n          sst: 1\n          sd: 112233\n"
	i := strings.Index(blocks, first)
	require.GreaterOrEqual(t, i, 0, "SMF snssaiInfos starts with 010203")
	j := strings.Index(blocks[i+len(first):], second)
	require.GreaterOrEqual(t, j, 0, "SMF snssaiInfos continues with 112233")
	j += i + len(first)
	return blocks[:i] + strings.Replace(first, "010203", "112233", 1) +
		blocks[i+len(first):j] + strings.Replace(second, "112233", "010203", 1) + blocks[j+len(second):]
}

// TestIntegrationSliceOrderFollowsAMF checks that an NF listing its slices in
// another order than AMF is renamed by value, not by position.
func TestIntegrationSliceOrderFollowsAMF(t *testing.T) {
	blocks := smfSlicesSwapped(t)

	t.Run("same values in another order change nothing", func(t *testing.T) {
		res, err := run(t, writeFile(t, "input.yaml", "global:\n  snssaiList:\n"+
			"    - {sst: 1, sd: \"010203\"}\n    - {sst: 1, sd: \"112233\"}\n"+blocks), t.TempDir())
		require.NoError(t, err)
		for _, c := range res.Changes {
			assert.NotContains(t, c.Path, "sNssai", "%s %s changed", c.NF, c.Path)
		}
	})

	t.Run("new values follow AMF's order", func(t *testing.T) {
		out := t.TempDir()
		_, err := run(t, writeFile(t, "input.yaml", "global:\n  snssaiList:\n"+
			"    - {sst: 1, sd: 0000AA}\n    - {sst: 1, sd: 0000BB}\n"+blocks), out)
		require.NoError(t, err)
		got := decodeAll(t, out)
		amf := got.AMF.Configuration.PlmnSupportList[0].SNssaiList
		assert.Equal(t, "0000AA", amf[0].Sd, "AMF's first slice was 010203")
		smf := got.SMF.Configuration.SNssaiInfo
		assert.Equal(t, "0000BB", smf[0].SNssai.Sd, "SMF's first entry was 112233")
		assert.Equal(t, "0000AA", smf[1].SNssai.Sd, "SMF's second entry was 010203")
	})
}

// TestIntegrationUserPlaneMismatch changes one of the UPF addresses written
// in both the SMF and the UPF block and expects the run to stop.
func TestIntegrationUserPlaneMismatch(t *testing.T) {
	blocks := strings.ReplaceAll(testfixture.NFBlocks(t), "\r\n", "\n")
	cases := []struct {
		name, old, new, want string
	}{
		{
			name: "UPF pfcp nodeID",
			old:  "    addr: 127.0.0.8\n    nodeID: 127.0.0.8\n", new: "    addr: 127.0.0.8\n    nodeID: 127.0.0.99\n",
			want: "[adapter] smf: no UPF node in userplaneInformation has upf pfcp.nodeID 127.0.0.99 (smf UPF nodeIDs [127.0.0.8])",
		},
		{
			name: "SMF UPF node addr",
			old:  "          nodeID: 127.0.0.8\n          addr: 127.0.0.8\n", new: "          nodeID: 127.0.0.8\n          addr: 127.0.0.99\n",
			want: "[adapter] smf: upNodes.UPF.addr 127.0.0.99 does not match upf pfcp.addr 127.0.0.8",
		},
		{
			name: "SMF N3 endpoint",
			old:  "              endpoints:\n                - 127.0.0.8\n", new: "              endpoints:\n                - 127.0.0.99\n",
			want: "[adapter] smf: upNodes.UPF.interfaces[0] N3 endpoint 127.0.0.99 is not an N3 address in upf gtpu.ifList [127.0.0.8]",
		},
		{
			name: "UPF gtpu address",
			old:  "    ifList:\n      - addr: 127.0.0.8\n", new: "    ifList:\n      - addr: 127.0.0.99\n",
			want: "[adapter] smf: upNodes.UPF.interfaces[0] N3 endpoint 127.0.0.8 is not an N3 address in upf gtpu.ifList [127.0.0.99]",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, 1, strings.Count(blocks, tc.old), "fixture text is unique")
			out := t.TempDir()
			_, err := run(t, writeFile(t, "input.yaml", strings.Replace(blocks, tc.old, tc.new, 1)), out)
			require.Error(t, err)
			assert.Equal(t, 3, generator.ExitCode(err))
			assert.Contains(t, err.Error(), tc.want)
			assert.Empty(t, snapshot(t, out), "nothing written")
		})
	}

	t.Run("SMF without a UPF block is not checked", func(t *testing.T) {
		_, err := run(t, writeFile(t, "input.yaml", testfixture.NFBlocks(t, "smf")), t.TempDir())
		require.NoError(t, err)
	})
}

func TestIntegrationDuplicateKeysRejected(t *testing.T) {
	cases := map[string]string{
		"in global":      "global:\n  tac: \"000001\"\n  tac: \"000002\"\n",
		"top-level NF":   "amf:\n  info: {version: 1.0.9}\namf:\n  info: {version: 1.0.9}\n",
		"inside a block": "amf:\n  configuration:\n    amfName: a\n    amfName: b\n",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, writeFile(t, "input.yaml", input), t.TempDir())
			require.Error(t, err)
			assert.Equal(t, 1, generator.ExitCode(err))
			assert.Contains(t, err.Error(), "already set in")
		})
	}
}
