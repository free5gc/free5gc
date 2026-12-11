package adapter

import (
	"net"
	"strconv"

	amffactory "github.com/free5gc/amf/pkg/factory"
	ausffactory "github.com/free5gc/ausf/pkg/factory"
	chffactory "github.com/free5gc/chf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/global"
	upffactory "github.com/free5gc/go-upf/pkg/factory"
	neffactory "github.com/free5gc/nef/pkg/factory"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
	scpfactory "github.com/free5gc/scp/pkg/factory"
	smffactory "github.com/free5gc/smf/pkg/factory"
	udmfactory "github.com/free5gc/udm/pkg/factory"
	udrfactory "github.com/free5gc/udr/pkg/factory"
)

// defaultSBIPort is the SBI port NFs use when sbi.port is 0.
const defaultSBIPort = 8000

// defaultEESPort is the UPF EES port used when ees.port is 0.
const defaultEESPort = 8088

// SCPAdapter applies global fields to scpcfg.yaml.
//
//   - nrf, nrfCertPem, sbiScheme, logger, timeouts: see applyCommon
//   - amfUri, ausfUri, chfUri, nefUri, nssfUri, pcfUri, smfUri, udmUri, udrUri:
//     derived from the SBI address of the matching NF block (see SCPAnchor)
//   - upfUri: derived from the EES address of the upf block
//
// The URIs are derived even without a global block. A URI whose NF block is
// absent keeps the value written in the SCP block.
type SCPAdapter struct {
	// Anchor holds the NF addresses as written in the input; nil derives
	// nothing.
	Anchor *SCPAnchor
}

// SBIEndpoint is the SBI address of one NF as written in its block.
type SBIEndpoint struct {
	Scheme       string
	BindingIPv4  string
	RegisterIPv4 string
	Port         int
}

// SCPAnchor is the set of NF addresses the SCP URIs are derived from.
type SCPAnchor struct {
	// SBI is the SBI address of each NF that has a block with an sbi section.
	SBI map[NFName]SBIEndpoint
	// UPFEES is the host:port of the UPF EES server; empty when the UPF block
	// has no ees section or no ees.ip.
	UPFEES string
}

// SCPSources are the NF blocks as read from the input. Absent NFs are nil.
type SCPSources struct {
	AMF  *amffactory.Config
	AUSF *ausffactory.Config
	CHF  *chffactory.Config
	NEF  *neffactory.Config
	NSSF *nssffactory.Config
	PCF  *pcffactory.Config
	SMF  *smffactory.Config
	UDM  *udmfactory.Config
	UDR  *udrfactory.Config
	UPF  *upffactory.Config
}

// NewSCPAnchor copies the NF addresses out of src. Call it before any adapter
// runs. NSSF's scheme is a models.UriScheme; it is copied as a string.
func NewSCPAnchor(src SCPSources) *SCPAnchor {
	a := &SCPAnchor{SBI: map[NFName]SBIEndpoint{}}
	if c := src.AMF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[AMF] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.AUSF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[AUSF] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.CHF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[CHF] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.NEF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[NEF] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.NSSF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[NSSF] = SBIEndpoint{string(s.Scheme), s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.PCF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[PCF] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.SMF; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[SMF] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.UDM; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[UDM] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.UDR; c != nil && c.Configuration != nil && c.Configuration.Sbi != nil {
		s := c.Configuration.Sbi
		a.SBI[UDR] = SBIEndpoint{s.Scheme, s.BindingIPv4, s.RegisterIPv4, s.Port}
	}
	if c := src.UPF; c != nil && c.EES != nil && c.EES.IP != "" {
		port := c.EES.Port
		if port == 0 {
			port = defaultEESPort
		}
		a.UPFEES = net.JoinHostPort(c.EES.IP, strconv.Itoa(port))
	}
	return a
}

var _ Adapter[scpfactory.Config] = SCPAdapter{}

func (SCPAdapter) NF() NFName       { return SCP }
func (SCPAdapter) FileName() string { return "scpcfg.yaml" }

func (s SCPAdapter) Apply(g *global.Global, cfg *scpfactory.Config, r *Recorder) error {
	if g == nil && s.Anchor == nil {
		return nil
	}
	c := cfg.Configuration
	if c == nil {
		return errMissingConfiguration
	}

	var scheme *string
	if g != nil {
		scheme = g.SbiScheme
	}
	s.deriveURIs(c, scheme, r)
	if g == nil {
		return nil
	}

	f := commonFields{
		IdleTimeout:     &c.IdleTimeout,
		ReadIdleTimeout: &c.ReadIdleTimeout,
		PingTimeout:     &c.PingTimeout,
		NrfUri:          &c.NrfUri,
		NrfCertPem:      &c.NrfCertPem,
	}
	if c.Sbi != nil {
		f.SbiScheme = &c.Sbi.Scheme
	}
	if cfg.Logger == nil && g.Logger != nil {
		cfg.Logger = &scpfactory.Logger{}
	}
	if cfg.Logger != nil {
		f.LoggerEnable, f.LoggerLevel, f.LoggerReportCaller =
			&cfg.Logger.Enable, &cfg.Logger.Level, &cfg.Logger.ReportCaller
	}
	applyCommon(g, SCP, f, r)
	return nil
}

// deriveURIs sets the per-NF URIs from the anchor. The SBI URI of an NF is
// scheme://host:port with
//   - scheme: global.sbiScheme when given, else the NF's sbi.scheme;
//   - host:   sbi.bindingIPv4, or sbi.registerIPv4 when binding is empty,
//     0.0.0.0 or ::. registerIPv4 is not preferred because under SCP it may
//     point at SCP itself, which would make SCP forward to itself;
//   - port:   sbi.port, or 8000 when 0.
//
// UPF has no SBI; its URI is http://<ees.ip>:<ees.port>.
func (s SCPAdapter) deriveURIs(c *scpfactory.Configuration, scheme *string, r *Recorder) {
	a := s.Anchor
	if a == nil {
		return
	}
	for _, t := range []struct {
		nf   NFName
		path string
		dst  *string
	}{
		{AMF, "amfUri", &c.AmfUri},
		{AUSF, "ausfUri", &c.AusfUri},
		{CHF, "chfUri", &c.ChfUri},
		{NEF, "nefUri", &c.NefUri},
		{NSSF, "nssfUri", &c.NssfUri},
		{PCF, "pcfUri", &c.PcfUri},
		{SMF, "smfUri", &c.SmfUri},
		{UDM, "udmUri", &c.UdmUri},
		{UDR, "udrUri", &c.UdrUri},
	} {
		ep, ok := a.SBI[t.nf]
		if !ok {
			continue
		}
		sch := ep.Scheme
		if scheme != nil {
			sch = *scheme
		}
		host := ep.BindingIPv4
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = ep.RegisterIPv4
		}
		port := ep.Port
		if port == 0 {
			port = defaultSBIPort
		}
		if sch == "" || host == "" {
			continue
		}
		Set(r, SCP, t.path, t.dst, sch+"://"+net.JoinHostPort(host, strconv.Itoa(port)))
	}
	if a.UPFEES != "" {
		Set(r, SCP, "upfUri", &c.UpfUri, "http://"+a.UPFEES)
	}
}

func (SCPAdapter) Validate(cfg *scpfactory.Config) error {
	_, err := cfg.Validate()
	return err
}
