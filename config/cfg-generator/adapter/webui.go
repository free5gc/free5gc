package adapter

import (
	"errors"
	"fmt"

	"github.com/free5gc/config/cfg-generator/global"
	webuifactory "github.com/free5gc/webconsole/backend/factory"
)

// WebUIAdapter applies global fields to webuicfg.yaml (webconsole).
//
//   - nrf, nrfCertPem, mongodb, logger: see applyCommon
//
// sbiScheme is not applied: webServer.scheme is the browser-facing server,
// not an SBI. WebUI has no PLMN, slice, DNN or SBI timeout settings.
type WebUIAdapter struct{}

var _ Adapter[webuifactory.Config] = WebUIAdapter{}

func (WebUIAdapter) NF() NFName       { return WEBUI }
func (WebUIAdapter) FileName() string { return "webuicfg.yaml" }

func (WebUIAdapter) Apply(g *global.Global, cfg *webuifactory.Config, r *Recorder) error {
	if g == nil {
		return nil
	}
	c := cfg.Configuration
	if c == nil {
		return errMissingConfiguration
	}

	f := commonFields{NrfUri: &c.NrfUri, NrfCertPem: &c.NrfCertPem, MongoPath: "mongodb"}
	if c.Mongodb == nil && g.MongoDB != nil {
		c.Mongodb = &webuifactory.Mongodb{}
	}
	if c.Mongodb != nil {
		f.MongoName, f.MongoUrl = &c.Mongodb.Name, &c.Mongodb.Url
	}
	if cfg.Logger == nil && g.Logger != nil {
		cfg.Logger = &webuifactory.Logger{}
	}
	if cfg.Logger != nil {
		f.LoggerEnable, f.LoggerLevel, f.LoggerReportCaller =
			&cfg.Logger.Enable, &cfg.Logger.Level, &cfg.Logger.ReportCaller
	}
	applyCommon(g, WEBUI, f, r)
	return nil
}

// Validate runs webconsole's own Validate and adds the URL checks its model
// lacks: it only requires nrfUri and mongodb.url to be non-empty.
func (WebUIAdapter) Validate(cfg *webuifactory.Config) error {
	var errs []error
	if _, err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if c := cfg.Configuration; c != nil {
		if !isAbsoluteURL(c.NrfUri) {
			errs = append(errs, fmt.Errorf("configuration.nrfUri %q must be an absolute URL", c.NrfUri))
		}
		if c.Mongodb != nil && !isMongoURL(c.Mongodb.Url) {
			errs = append(errs, fmt.Errorf("configuration.mongodb.url %q must start with mongodb://", c.Mongodb.Url))
		}
	}
	return errors.Join(errs...)
}
