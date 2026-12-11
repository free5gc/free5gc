package adapter

import (
	"fmt"
	"slices"

	"github.com/free5gc/config/cfg-generator/global"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
)

// PCFAdapter applies global fields to pcfcfg.yaml.
//
//   - dnnList: configuration.dnnList controls NRF registration. With an AMF
//     anchor, configured DNNs follow the shared mapping and PCF-only DNNs are kept.
//   - nrf, nrfCertPem, sbiScheme, mongodb, logger, timeouts: see applyCommon
type PCFAdapter struct {
	Anchor *SliceAnchor
}

var _ Adapter[pcffactory.Config] = PCFAdapter{}

func (PCFAdapter) NF() NFName       { return PCF }
func (PCFAdapter) FileName() string { return "pcfcfg.yaml" }

func (p PCFAdapter) Apply(g *global.Global, cfg *pcffactory.Config, r *Recorder) error {
	if g == nil {
		return nil
	}
	c := cfg.Configuration
	if c == nil {
		return errMissingConfiguration
	}

	dnns := g.Dnns
	if len(g.Dnns) > 0 && len(c.DnnList) > 0 && p.Anchor != nil && len(p.Anchor.Dnns) == len(g.Dnns) {
		var mapped distinct[string]
		for _, dnn := range c.DnnList {
			if i := slices.Index(p.Anchor.Dnns, dnn); i >= 0 {
				dnn = g.Dnns[i]
			}
			mapped.add(dnn)
		}
		dnns = mapped.order
	}
	if dnns != nil && !slices.Equal(c.DnnList, dnns) {
		r.Changes = append(r.Changes, Change{NF: PCF, Path: "dnnList",
			Old: fmt.Sprint(c.DnnList), New: fmt.Sprint(dnns)})
		c.DnnList = slices.Clone(dnns)
	}

	f := commonFields{
		IdleTimeout:     &c.IdleTimeout,
		ReadIdleTimeout: &c.ReadIdleTimeout,
		PingTimeout:     &c.PingTimeout,
		NrfUri:          &c.NrfUri,
		NrfCertPem:      &c.NrfCertPem,
		MongoPath:       "mongodb",
	}
	if c.Sbi != nil {
		f.SbiScheme = &c.Sbi.Scheme
	}
	if c.Mongodb == nil && g.MongoDB != nil {
		c.Mongodb = &pcffactory.Mongodb{}
	}
	if c.Mongodb != nil {
		f.MongoName, f.MongoUrl = &c.Mongodb.Name, &c.Mongodb.Url
	}
	if cfg.Logger == nil && g.Logger != nil {
		cfg.Logger = &pcffactory.Logger{}
	}
	if cfg.Logger != nil {
		f.LoggerEnable, f.LoggerLevel, f.LoggerReportCaller =
			&cfg.Logger.Enable, &cfg.Logger.Level, &cfg.Logger.ReportCaller
	}
	applyCommon(g, PCF, f, r)
	return nil
}

func (PCFAdapter) Validate(cfg *pcffactory.Config) error {
	_, err := cfg.Validate()
	return err
}
