package generator

import (
	"fmt"
	"os"
	"sort"
	"strings"

	amffactory "github.com/free5gc/amf/pkg/factory"
	ausffactory "github.com/free5gc/ausf/pkg/factory"
	bsffactory "github.com/free5gc/bsf/pkg/factory"
	chffactory "github.com/free5gc/chf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/config/cfg-generator/internal/yamlutil"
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

// Input is the integrated input file: one YAML document whose top-level keys
// are `global` and one key per NF. NF blocks are decoded straight into each
// NF's own factory.Config, which keeps string fields such as sd "010203" and
// mnc "01" intact (a generic map would turn them into 4227 and 1).
//
// Every NF field is a pointer: an absent NF is nil and gets no output file.
// Extra instances such as amf2 extend their NF block and are in Instances.
type Input struct {
	Global *global.Global       `yaml:"global"`
	UPF    *upffactory.Config   `yaml:"upf,omitempty"`
	NRF    *nrffactory.Config   `yaml:"nrf,omitempty"`
	AMF    *amffactory.Config   `yaml:"amf,omitempty"`
	SMF    *smffactory.Config   `yaml:"smf,omitempty"`
	UDR    *udrfactory.Config   `yaml:"udr,omitempty"`
	PCF    *pcffactory.Config   `yaml:"pcf,omitempty"`
	UDM    *udmfactory.Config   `yaml:"udm,omitempty"`
	NSSF   *nssffactory.Config  `yaml:"nssf,omitempty"`
	AUSF   *ausffactory.Config  `yaml:"ausf,omitempty"`
	CHF    *chffactory.Config   `yaml:"chf,omitempty"`
	NEF    *neffactory.Config   `yaml:"nef,omitempty"`
	SCP    *scpfactory.Config   `yaml:"scp,omitempty"`
	BSF    *bsffactory.Config   `yaml:"bsf,omitempty"`
	N3IWF  *n3iwffactory.Config `yaml:"n3iwf,omitempty"`
	TNGF   *tngffactory.Config  `yaml:"tngf,omitempty"`
	WebUI  *webuifactory.Config `yaml:"webui,omitempty"`

	// Instances are the extra NF instances (amf2, upf1, ...), in input order.
	Instances []Instance `yaml:"-"`

	// outputs names the blocks an overlay generates; nil means all of them.
	// The other blocks still serve as the anchor and derivation sources.
	outputs map[string]bool
}

// supportedNFs maps the top-level keys accepted besides `global` to their
// config types, as the Input fields declare them.
var supportedNFs = nfTypes()

// Load reads and decodes the integrated input file.
//
// It parses the input three times:
//  1. strictly, to reject unknown keys inside `global`, unknown top-level
//     keys and duplicate keys (yaml.v2 non-strict decoding would silently
//     ignore a typo);
//  2. as yaml.v3 nodes, to reject keys an NF block's config type does not
//     have (see unknownNFKeys);
//  3. leniently with yaml.v2, exactly as the NFs' own loaders decode their
//     files, so NF blocks accept whatever the NFs accept.
//
// Step 3 deliberately does not use free-ran-ue/util.LoadFromYaml: on a decode
// error it returns before closing the file (util v0.2.1, yaml.go), which
// leaks the handle and, on Windows, keeps the file locked. It also pulls in
// gin, quic-go and the MongoDB driver as transitive dependencies. The decode
// semantics are identical (both are yaml.v2 non-strict).
func Load(path string) (*Input, error) {
	return LoadWithOverlay(path, "")
}

// LoadWithOverlay loads path with the overlay file merged in (see
// applyOverlay). An empty overlay loads path alone.
func LoadWithOverlay(path, overlay string) (*Input, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, stageErr(StageInput, fmt.Errorf("%s: %w", path, err))
	}
	var outputs map[string]bool
	if overlay != "" {
		if data, outputs, err = applyOverlay(data, path, overlay); err != nil {
			return nil, stageErr(StageInput, err)
		}
		path = path + " + " + overlay
	}
	data, own, err := expandInstances(data, path)
	if err != nil {
		return nil, stageErr(StageInput, err)
	}

	var probe struct {
		Global *global.Global         `yaml:"global"`
		Rest   map[string]interface{} `yaml:",inline"`
	}
	if err = yamlutil.DecodeStrict(data, path, &probe); err != nil {
		return nil, stageErr(StageInput, err)
	}
	unknownKeys, err := unknownNFKeys(data, path)
	if err != nil {
		return nil, stageErr(StageInput, err)
	}
	if len(unknownKeys) > 0 {
		return nil, stageErr(StageInput, unknownKeys...)
	}

	var unknown []error
	keys := make([]string, 0, len(probe.Rest))
	for k := range probe.Rest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if nfTypeOf(k) == nil {
			unknown = append(unknown, fmt.Errorf("%s: unsupported top-level key %q", path, k))
		}
	}
	if len(unknown) > 0 {
		return nil, stageErr(StageInput, unknown...)
	}

	in := &Input{outputs: outputs}
	if err = yamlutil.Decode(data, in); err != nil {
		return nil, stageErr(StageInput, fmt.Errorf("%s: %w", path, err))
	}
	if in.Instances, err = decodeInstances(data, path, own); err != nil {
		return nil, stageErr(StageInput, err)
	}
	return in, nil
}

// Units binds every present NF block, then every instance, to its adapter,
// in run.sh start order. With an overlay only the blocks it names are bound.
func (in *Input) Units() []*adapter.Unit {
	anchor := adapter.AMFSliceAnchor(in.AMF)
	scp := in.scpAnchor()
	var units []*adapter.Unit
	add := func(key string, u *adapter.Unit) {
		if u != nil && (in.outputs == nil || in.outputs[key]) {
			units = append(units, u)
		}
	}
	for _, b := range []struct {
		nf  string
		cfg any
	}{
		{"upf", in.UPF}, {"nrf", in.NRF}, {"amf", in.AMF}, {"smf", in.SMF}, {"udr", in.UDR},
		{"pcf", in.PCF}, {"udm", in.UDM}, {"nssf", in.NSSF}, {"ausf", in.AUSF}, {"chf", in.CHF},
		{"nef", in.NEF}, {"scp", in.SCP}, {"bsf", in.BSF}, {"n3iwf", in.N3IWF}, {"tngf", in.TNGF},
		{"webui", in.WebUI},
	} {
		add(b.nf, bind(b.nf, b.cfg, anchor, scp, false, false))
	}
	for _, inst := range in.Instances {
		u := bind(inst.NF, inst.Cfg, anchor, scp, true, inst.OwnNrfCertPem)
		if u != nil {
			u.NF = adapter.NFName(inst.Key)
			u.FileName = instanceFile(u.FileName, strings.TrimPrefix(inst.Key, inst.NF))
		}
		add(inst.Key, u)
	}
	return units
}

// bind binds cfg (nil or a pointer to nf's config type) to nf's adapter.
// An instance maps slices and DNNs through the amf block like every other
// NF; own keeps the instance's nrfCertPem.
func bind(nf string, cfg any, anchor *adapter.SliceAnchor, scp *adapter.SCPAnchor, instance, own bool) *adapter.Unit {
	switch nf {
	case "upf":
		return bindAs[upffactory.Config](adapter.UPFAdapter{Anchor: anchor}, cfg, own)
	case "nrf":
		return bindAs[nrffactory.Config](adapter.NRFAdapter{}, cfg, own)
	case "amf":
		a := adapter.AMFAdapter{}
		if instance {
			a.Anchor = anchor
		}
		return bindAs[amffactory.Config](a, cfg, own)
	case "smf":
		return bindAs[smffactory.Config](adapter.SMFAdapter{Anchor: anchor}, cfg, own)
	case "udr":
		return bindAs[udrfactory.Config](adapter.UDRAdapter{}, cfg, own)
	case "pcf":
		return bindAs[pcffactory.Config](adapter.PCFAdapter{Anchor: anchor}, cfg, own)
	case "udm":
		return bindAs[udmfactory.Config](adapter.UDMAdapter{}, cfg, own)
	case "nssf":
		return bindAs[nssffactory.Config](adapter.NSSFAdapter{Anchor: anchor}, cfg, own)
	case "ausf":
		return bindAs[ausffactory.Config](adapter.AUSFAdapter{}, cfg, own)
	case "chf":
		return bindAs[chffactory.Config](adapter.CHFAdapter{}, cfg, own)
	case "nef":
		return bindAs[neffactory.Config](adapter.NEFAdapter{}, cfg, own)
	case "scp":
		return bindAs[scpfactory.Config](adapter.SCPAdapter{Anchor: scp}, cfg, own)
	case "bsf":
		return bindAs[bsffactory.Config](adapter.BSFAdapter{}, cfg, own)
	case "n3iwf":
		return bindAs[n3iwffactory.Config](adapter.N3IWFAdapter{Anchor: anchor}, cfg, own)
	case "tngf":
		return bindAs[tngffactory.Config](adapter.TNGFAdapter{Anchor: anchor}, cfg, own)
	case "webui":
		return bindAs[webuifactory.Config](adapter.WebUIAdapter{}, cfg, own)
	}
	return nil
}

// deriveNrfCertPem sets Global.NrfCertPem to the nrf block's
// configuration.sbi.cert.pem, the certificate the other NFs verify the NRF
// with. Without an nrf block or a cert path, every NF keeps its own value.
func (in *Input) deriveNrfCertPem() {
	if in.NRF == nil || in.NRF.Configuration == nil || in.NRF.Configuration.Sbi == nil ||
		in.NRF.Configuration.Sbi.Cert == nil || in.NRF.Configuration.Sbi.Cert.Pem == "" {
		return
	}
	if in.Global == nil {
		in.Global = &global.Global{}
	}
	pem := in.NRF.Configuration.Sbi.Cert.Pem
	in.Global.NrfCertPem = &pem
}

// scpAnchor copies the NF addresses SCP's URIs are derived from, before any
// adapter changes them.
func (in *Input) scpAnchor() *adapter.SCPAnchor {
	return adapter.NewSCPAnchor(adapter.SCPSources{
		AMF: in.AMF, AUSF: in.AUSF, CHF: in.CHF, NEF: in.NEF, NSSF: in.NSSF,
		PCF: in.PCF, SMF: in.SMF, UDM: in.UDM, UDR: in.UDR, UPF: in.UPF,
	})
}
