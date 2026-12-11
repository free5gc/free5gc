package generator

import (
	"fmt"
	"os"
	"sort"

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
}

// supportedNFs lists the top-level keys accepted besides `global`.
var supportedNFs = map[string]bool{
	string(adapter.UPF): true, string(adapter.NRF): true, string(adapter.AMF): true,
	string(adapter.SMF): true, string(adapter.UDR): true, string(adapter.PCF): true,
	string(adapter.UDM): true, string(adapter.NSSF): true, string(adapter.AUSF): true,
	string(adapter.CHF): true, string(adapter.NEF): true, string(adapter.SCP): true,
	string(adapter.BSF): true, string(adapter.N3IWF): true, string(adapter.TNGF): true,
	string(adapter.WEBUI): true,
}

// Load reads and decodes the integrated input file.
//
// It decodes twice:
//  1. strictly, to reject unknown keys inside `global` and unknown top-level
//     keys (yaml.v2 non-strict decoding would silently ignore a typo);
//  2. leniently with yaml.v2, exactly as the NFs' own loaders decode their
//     files, so NF blocks accept whatever the NFs accept.
//
// Step 2 deliberately does not use free-ran-ue/util.LoadFromYaml: on a decode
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
	if overlay != "" {
		if data, err = applyOverlay(data, path, overlay); err != nil {
			return nil, stageErr(StageInput, err)
		}
		path = path + " + " + overlay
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
		if !supportedNFs[k] {
			unknown = append(unknown, fmt.Errorf("%s: unsupported top-level key %q", path, k))
		}
	}
	if len(unknown) > 0 {
		return nil, stageErr(StageInput, unknown...)
	}

	in := &Input{}
	if err = yamlutil.Decode(data, in); err != nil {
		return nil, stageErr(StageInput, fmt.Errorf("%s: %w", path, err))
	}
	return in, nil
}

// Units binds every present NF block to its adapter, in run.sh start order.
func (in *Input) Units() []*adapter.Unit {
	var units []*adapter.Unit
	for _, u := range []*adapter.Unit{
		adapter.Bind[upffactory.Config](adapter.UPFAdapter{}, in.UPF),
		adapter.Bind[nrffactory.Config](adapter.NRFAdapter{}, in.NRF),
		adapter.Bind[amffactory.Config](adapter.AMFAdapter{}, in.AMF),
		adapter.Bind[smffactory.Config](adapter.SMFAdapter{}, in.SMF),
		adapter.Bind[udrfactory.Config](adapter.UDRAdapter{}, in.UDR),
		adapter.Bind[pcffactory.Config](adapter.PCFAdapter{}, in.PCF),
		adapter.Bind[udmfactory.Config](adapter.UDMAdapter{}, in.UDM),
		adapter.Bind[nssffactory.Config](adapter.NSSFAdapter{Anchor: adapter.AMFSliceAnchor(in.AMF)}, in.NSSF),
		adapter.Bind[ausffactory.Config](adapter.AUSFAdapter{}, in.AUSF),
		adapter.Bind[chffactory.Config](adapter.CHFAdapter{}, in.CHF),
		adapter.Bind[neffactory.Config](adapter.NEFAdapter{}, in.NEF),
		adapter.Bind[scpfactory.Config](adapter.SCPAdapter{Anchor: in.scpAnchor()}, in.SCP),
		adapter.Bind[bsffactory.Config](adapter.BSFAdapter{}, in.BSF),
		adapter.Bind[n3iwffactory.Config](adapter.N3IWFAdapter{}, in.N3IWF),
		adapter.Bind[tngffactory.Config](adapter.TNGFAdapter{}, in.TNGF),
		adapter.Bind[webuifactory.Config](adapter.WebUIAdapter{}, in.WebUI),
	} {
		if u != nil {
			units = append(units, u)
		}
	}
	return units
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
