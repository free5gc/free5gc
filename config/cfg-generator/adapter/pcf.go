package adapter

import (
	"fmt"
	"slices"

	"github.com/free5gc/config/cfg-generator/global"
	pcffactory "github.com/free5gc/pcf/pkg/factory"
)

// PCFAdapter applies global fields to pcfcfg.yaml.
//
//   - dnnList: configuration.dnnList controls NRF registration capabilities.
//   - nrf, nrfCertPem, sbiScheme, mongodb, logger, timeouts: see applyCommon
type PCFAdapter struct{}

var _ Adapter[pcffactory.Config] = PCFAdapter{}

func (PCFAdapter) NF() NFName       { return PCF }
func (PCFAdapter) FileName() string { return "pcfcfg.yaml" }

func (PCFAdapter) Apply(g *global.Global, cfg *pcffactory.Config, r *Recorder) error {
	if g == nil {
		return nil
	}
	c := cfg.Configuration
	if c == nil {
		return errMissingConfiguration
	}

	if g.Dnns != nil && !slices.Equal(c.DnnList, g.Dnns) {
		r.Changes = append(r.Changes, Change{NF: PCF, Path: "dnnList",
			Old: fmt.Sprint(c.DnnList), New: fmt.Sprint(g.Dnns)})
		c.DnnList = slices.Clone(g.Dnns)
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
