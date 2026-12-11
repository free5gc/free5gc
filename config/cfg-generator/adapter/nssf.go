package adapter

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/free5gc/openapi/models"

	amffactory "github.com/free5gc/amf/pkg/factory"
	"github.com/free5gc/config/cfg-generator/global"
	nssffactory "github.com/free5gc/nssf/pkg/factory"
)

// NSSFAdapter applies global fields to nssfcfg.yaml.
//
// NSSF mixes this deployment's data with demo, roaming and foreign-TA data, so
// it is rewritten relative to a home anchor taken from the AMF block (the home
// PLMN and the S-NSSAIs AMF serves, as written in the input). Only references
// to the old home PLMN and to the anchor slices are changed:
//
//   - plmn: supportedPlmnList[*], supportedNssaiInPlmnList[*].plmnId,
//     taList[*].tai.plmnId, amfList/amfSetList availability TAIs, when equal
//     to the old home PLMN. Roaming partners (mappingListFromPlmn homePlmnId,
//     restrictedSnssaiList) and other PLMNs are kept.
//   - snssaiList: the anchor slices are mapped to global.snssaiList by
//     position (AMF's mapping) in supportedNssaiInPlmnList[home], nsiList[*],
//     taList[home TAI], amfList/amfSetList availability data[home TAI] and
//     mappingListFromPlmn[*].mappingOfSnssai[*].servingSnssai. Other slices
//     are kept; duplicates created by the mapping are removed from slice
//     lists, and duplicate nsiList entries are an error.
//   - nrf:  nrfUri; nsiList[*].nsiInformationList[*].nrfId and
//     amfSetList[*].nrfAmfSet are rewritten only when they start with the
//     original nrfUri (other NRFs, e.g. localhost:8084, are kept).
//   - nrfCertPem, sbiScheme, logger, timeouts: see applyCommon
//
// Without an AMF anchor the home PLMN falls back to the single PLMN of
// supportedPlmnList and slices are reported as not applied.
type NSSFAdapter struct {
	// Anchor is AMF's home PLMN and slices before any change; nil when the
	// input has no AMF block.
	Anchor *SliceAnchor
}

// SliceAnchor identifies the home PLMN, slices and DNNs of this deployment,
// as the AMF block lists them. The other NFs map global snssaiList and dnnList
// through it, so their own ordering does not matter.
type SliceAnchor struct {
	Plmn    *models.PlmnId
	Snssais []models.Snssai
	Dnns    []string
}

const (
	amfSnssaiWhere = "amf plmnSupportList[*].snssaiList"
	amfDnnWhere    = "amf supportDnnList"
)

// AMFSliceAnchor copies AMF's first plmnSupportList PLMN and its distinct
// S-NSSAIs and DNNs. Call it before any adapter runs. It returns nil when cfg
// has no configuration block.
func AMFSliceAnchor(cfg *amffactory.Config) *SliceAnchor {
	if cfg == nil || cfg.Configuration == nil {
		return nil
	}
	a := &SliceAnchor{Snssais: amfSnssais(cfg.Configuration), Dnns: amfDnns(cfg.Configuration)}
	for _, item := range cfg.Configuration.PlmnSupportList {
		if item.PlmnId != nil {
			p := *item.PlmnId
			a.Plmn = &p
			break
		}
	}
	return a
}

// snssaiMap maps global snssaiList for an NF whose distinct S-NSSAIs are
// found. Without an anchor (no AMF block) the NF's own order is used.
func (a *SliceAnchor) snssaiMap(found, global []models.Snssai, where string) (map[models.Snssai]models.Snssai, error) {
	if a == nil {
		return buildValueMap(found, global, "snssaiList", where)
	}
	return anchoredMap(a.Snssais, found, global, "snssaiList", amfSnssaiWhere, where)
}

// dnnMap is snssaiMap for global dnnList.
func (a *SliceAnchor) dnnMap(found, global []string, where string) (map[string]string, error) {
	if a == nil {
		return buildValueMap(found, global, "dnnList", where)
	}
	return anchoredMap(a.Dnns, found, global, "dnnList", amfDnnWhere, where)
}

var _ Adapter[nssffactory.Config] = NSSFAdapter{}

func (NSSFAdapter) NF() NFName       { return NSSF }
func (NSSFAdapter) FileName() string { return "nssfcfg.yaml" }

func (n NSSFAdapter) Apply(g *global.Global, cfg *nssffactory.Config, r *Recorder) error {
	if g == nil {
		return nil
	}
	c := cfg.Configuration
	if c == nil {
		return errMissingConfiguration
	}

	home := n.homePlmn(c)
	mapped := false
	if g.Snssais != nil {
		var err error
		if mapped, err = n.applySlices(g, c, home, r); err != nil {
			return err
		}
	}
	if p := g.Plmn; p != nil {
		if home == nil {
			r.NotApply(NSSF, "plmn", "NSSF home PLMN is ambiguous without an AMF block", fmt.Sprint(*p))
		} else {
			nssfApplyPlmn(c, *home, *p, r)
		}
	}
	if mapped {
		newHome := home
		if g.Plmn != nil {
			newHome = g.Plmn
		}
		if missing := nssfMissingSlices(c, newHome, g.Snssais); len(missing) > 0 {
			r.NotApply(NSSF, "snssaiList", "slices are missing from the NSSF home PLMN supported list",
				fmt.Sprint(missing))
		}
	}

	if g.Nrf != nil && c.NrfUri != "" {
		oldURI, newURI := c.NrfUri, g.Nrf.URI()
		for i := range c.NsiList {
			for j := range c.NsiList[i].NsiInformationList {
				info := &c.NsiList[i].NsiInformationList[j]
				if v, ok := replaceURIPrefix(info.NrfId, oldURI, newURI); ok {
					Set(r, NSSF, fmt.Sprintf("nsiList[%d].nsiInformationList[%d].nrfId", i, j), &info.NrfId, v)
				}
			}
		}
		for i := range c.AmfSetList {
			set := &c.AmfSetList[i]
			if v, ok := replaceURIPrefix(set.NrfAmfSet, oldURI, newURI); ok {
				Set(r, NSSF, fmt.Sprintf("amfSetList[%d].nrfAmfSet", i), &set.NrfAmfSet, v)
			}
		}
	}

	f := commonFields{
		IdleTimeout:     &c.IdleTimeout,
		ReadIdleTimeout: &c.ReadIdleTimeout,
		PingTimeout:     &c.PingTimeout,
		NrfUri:          &c.NrfUri,
		NrfCertPem:      &c.NrfCertPem,
	}
	// NSSF types sbi.scheme as models.UriScheme, so it is set here rather
	// than through commonFields.SbiScheme (*string).
	if g.SbiScheme != nil && c.Sbi != nil {
		Set(r, NSSF, "sbi.scheme", &c.Sbi.Scheme, models.UriScheme(*g.SbiScheme))
	}
	if cfg.Logger == nil && g.Logger != nil {
		cfg.Logger = &nssffactory.Logger{}
	}
	if cfg.Logger != nil {
		f.LoggerEnable, f.LoggerLevel, f.LoggerReportCaller =
			&cfg.Logger.Enable, &cfg.Logger.Level, &cfg.Logger.ReportCaller
	}
	applyCommon(g, NSSF, f, r)
	return nil
}

// homePlmn returns the old home PLMN: the anchor's, or else the only distinct
// PLMN of supportedPlmnList. It returns nil when neither identifies one.
func (n NSSFAdapter) homePlmn(c *nssffactory.Configuration) *models.PlmnId {
	if n.Anchor != nil && n.Anchor.Plmn != nil {
		p := *n.Anchor.Plmn
		return &p
	}
	var d distinct[models.PlmnId]
	for _, p := range c.SupportedPlmnList {
		d.add(p)
	}
	if len(d.order) != 1 {
		return nil
	}
	return &d.order[0]
}

// applySlices maps the anchor slices to g.Snssais in every home reference.
// It reports false, without error, when there is no anchor to map from.
func (n NSSFAdapter) applySlices(g *global.Global, c *nssffactory.Configuration, home *models.PlmnId,
	r *Recorder,
) (bool, error) {
	if n.Anchor == nil || len(n.Anchor.Snssais) == 0 || home == nil {
		r.NotApply(NSSF, "snssaiList", "NSSF slices are mapped through the AMF block, which is missing",
			fmt.Sprint(g.Snssais))
		return false, nil
	}
	m, err := buildValueMap(n.Anchor.Snssais, g.Snssais, "snssaiList", amfSnssaiWhere)
	if err != nil {
		return false, err
	}

	for i := range c.SupportedNssaiInPlmnList {
		item := &c.SupportedNssaiInPlmnList[i]
		if item.PlmnId == nil || *item.PlmnId != *home {
			continue
		}
		base := fmt.Sprintf("supportedNssaiInPlmnList[%d].supportedSnssaiList", i)
		for j := range item.SupportedSnssaiList {
			mapSnssai(r, NSSF, fmt.Sprintf("%s[%d]", base, j), &item.SupportedSnssaiList[j], m)
		}
		item.SupportedSnssaiList = dedupSnssais(r, base, item.SupportedSnssaiList)
	}

	seen := map[models.Snssai]int{}
	for i := range c.NsiList {
		s := c.NsiList[i].Snssai
		if s == nil {
			continue
		}
		mapSnssai(r, NSSF, fmt.Sprintf("nsiList[%d].snssai", i), s, m)
		if j, dup := seen[*s]; dup {
			return false, fmt.Errorf("nsiList[%d] and nsiList[%d] both describe S-NSSAI %v after slice mapping; "+
				"merge them in the nssf block", j, i, *s)
		}
		seen[*s] = i
	}

	for i := range c.TaList {
		ta := &c.TaList[i]
		if !taiInPlmn(ta.Tai, *home) {
			continue
		}
		base := fmt.Sprintf("taList[%d].supportedSnssaiList", i)
		ta.SupportedSnssaiList = mapExtSnssais(r, base, ta.SupportedSnssaiList, m)
	}
	for i := range c.AmfList {
		mapAvailability(r, fmt.Sprintf("amfList[%d]", i), c.AmfList[i].SupportedNssaiAvailabilityData, *home, m)
	}
	for i := range c.AmfSetList {
		mapAvailability(r, fmt.Sprintf("amfSetList[%d]", i), c.AmfSetList[i].SupportedNssaiAvailabilityData,
			*home, m)
	}

	for i := range c.MappingListFromPlmn {
		for j := range c.MappingListFromPlmn[i].MappingOfSnssai {
			mapSnssai(r, NSSF, fmt.Sprintf("mappingListFromPlmn[%d].mappingOfSnssai[%d].servingSnssai", i, j),
				c.MappingListFromPlmn[i].MappingOfSnssai[j].ServingSnssai, m)
		}
	}
	return true, nil
}

func mapAvailability(r *Recorder, base string, data []models.Nssf_NSSAIAvail_SupportedNssaiAvailabilityData,
	home models.PlmnId, m map[models.Snssai]models.Snssai,
) {
	for j := range data {
		if !taiInPlmn(data[j].Tai, home) {
			continue
		}
		path := fmt.Sprintf("%s.supportedNssaiAvailabilityData[%d].supportedSnssaiList", base, j)
		data[j].SupportedSnssaiList = mapExtSnssais(r, path, data[j].SupportedSnssaiList, m)
	}
}

// mapExtSnssais maps plain S-NSSAIs (no SD range or wildcard) through m and
// removes duplicates the mapping created.
func mapExtSnssais(r *Recorder, base string, list []models.ExtSnssai,
	m map[models.Snssai]models.Snssai,
) []models.ExtSnssai {
	for k := range list {
		e := &list[k]
		if len(e.SdRanges) > 0 || e.WildcardSd {
			continue
		}
		to, ok := m[models.Snssai{Sst: e.Sst, Sd: e.Sd}]
		if !ok {
			continue
		}
		path := fmt.Sprintf("%s[%d]", base, k)
		Set(r, NSSF, path+".sst", &e.Sst, to.Sst)
		Set(r, NSSF, path+".sd", &e.Sd, to.Sd)
	}
	out := list[:0]
	seen := map[models.Snssai]bool{}
	for k, e := range list {
		if len(e.SdRanges) == 0 && !e.WildcardSd {
			key := models.Snssai{Sst: e.Sst, Sd: e.Sd}
			if seen[key] {
				recordDuplicate(r, fmt.Sprintf("%s[%d]", base, k), key)
				continue
			}
			seen[key] = true
		}
		out = append(out, e)
	}
	return out
}

func dedupSnssais(r *Recorder, base string, list []models.Snssai) []models.Snssai {
	out := list[:0]
	seen := map[models.Snssai]bool{}
	for k, s := range list {
		if seen[s] {
			recordDuplicate(r, fmt.Sprintf("%s[%d]", base, k), s)
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func recordDuplicate(r *Recorder, path string, s models.Snssai) {
	r.Changes = append(r.Changes, Change{NF: NSSF, Path: path, Old: fmt.Sprint(s), New: "<removed duplicate>"})
}

func taiInPlmn(tai *models.Tai, plmn models.PlmnId) bool {
	return tai != nil && tai.PlmnId != nil && *tai.PlmnId == plmn
}

// nssfApplyPlmn replaces the old home PLMN with p wherever NSSF describes its
// own PLMN or TAs. Roaming partner PLMNs are not touched.
func nssfApplyPlmn(c *nssffactory.Configuration, old, p models.PlmnId, r *Recorder) {
	set := func(path string, id *models.PlmnId) {
		if id == nil || *id != old {
			return
		}
		Set(r, NSSF, path+".mcc", &id.Mcc, p.Mcc)
		Set(r, NSSF, path+".mnc", &id.Mnc, p.Mnc)
	}
	for i := range c.SupportedPlmnList {
		set(fmt.Sprintf("supportedPlmnList[%d]", i), &c.SupportedPlmnList[i])
	}
	for i := range c.SupportedNssaiInPlmnList {
		set(fmt.Sprintf("supportedNssaiInPlmnList[%d].plmnId", i), c.SupportedNssaiInPlmnList[i].PlmnId)
	}
	for i := range c.TaList {
		if t := c.TaList[i].Tai; t != nil {
			set(fmt.Sprintf("taList[%d].tai.plmnId", i), t.PlmnId)
		}
	}
	avail := func(base string, data []models.Nssf_NSSAIAvail_SupportedNssaiAvailabilityData) {
		for j := range data {
			path := fmt.Sprintf("%s.supportedNssaiAvailabilityData[%d]", base, j)
			if t := data[j].Tai; t != nil {
				set(path+".tai.plmnId", t.PlmnId)
			}
			for k := range data[j].TaiList {
				set(fmt.Sprintf("%s.taiList[%d].plmnId", path, k), data[j].TaiList[k].PlmnId)
			}
		}
	}
	for i := range c.AmfList {
		avail(fmt.Sprintf("amfList[%d]", i), c.AmfList[i].SupportedNssaiAvailabilityData)
	}
	for i := range c.AmfSetList {
		avail(fmt.Sprintf("amfSetList[%d]", i), c.AmfSetList[i].SupportedNssaiAvailabilityData)
	}
}

// nssfMissingSlices returns the non-standard wanted slices absent from the
// supported list of home. NSSF accepts standard slices (SST 1-3, no SD)
// without configuration.
func nssfMissingSlices(c *nssffactory.Configuration, home *models.PlmnId, wanted []models.Snssai) []models.Snssai {
	var supported []models.Snssai
	found := false
	if home != nil {
		for _, item := range c.SupportedNssaiInPlmnList {
			if item.PlmnId != nil && *item.PlmnId == *home {
				supported, found = item.SupportedSnssaiList, true
				break
			}
		}
	}
	var missing []models.Snssai
	for _, s := range wanted {
		standard := s.Sst >= 1 && s.Sst <= 3 && s.Sd == ""
		if (found && standard) || slices.Contains(supported, s) {
			continue
		}
		missing = append(missing, s)
	}
	return missing
}

// replaceURIPrefix returns v with the URI prefix oldURI replaced by newURI.
// It matches only whole URI prefixes: oldURI must be followed by '/' or the
// end of v, so "http://h:8000" does not match "http://h:80001/...".
func replaceURIPrefix(v, oldURI, newURI string) (string, bool) {
	if oldURI == "" || !strings.HasPrefix(v, oldURI) {
		return v, false
	}
	rest := v[len(oldURI):]
	if rest != "" && !strings.HasPrefix(rest, "/") {
		return v, false
	}
	return newURI + rest, true
}

// Validate runs NSSF's own Validate and adds the checks its model lacks:
// sbi, nrfUri and serviceNameList carry no valid tags, so NSSF accepts them
// missing.
func (NSSFAdapter) Validate(cfg *nssffactory.Config) error {
	var errs []error
	if _, err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if c := cfg.Configuration; c != nil {
		if c.Sbi == nil {
			errs = append(errs, errors.New("configuration.sbi is required"))
		} else if !isHTTPScheme(string(c.Sbi.Scheme)) {
			errs = append(errs, fmt.Errorf("configuration.sbi.scheme %q must be http or https", c.Sbi.Scheme))
		}
		if !isAbsoluteURL(c.NrfUri) {
			errs = append(errs, fmt.Errorf("configuration.nrfUri %q must be an absolute URL", c.NrfUri))
		}
		if len(c.ServiceNameList) == 0 {
			errs = append(errs, errors.New("configuration.serviceNameList is required"))
		}
	}
	return errors.Join(errs...)
}
