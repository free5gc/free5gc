// Package adapter applies the global configuration to individual NF configs.
//
// Each NF has a typed Adapter that knows exactly which fields of that NF's
// factory.Config correspond to which global fields. Adapters are bound to a
// concrete config value via Bind, producing a type-erased Unit that the
// generator can iterate over uniformly.
package adapter

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/config/cfg-generator/internal/yamlutil"
)

// NFName identifies an NF and is also its key in the integrated input file.
type NFName string

const (
	AMF   NFName = "amf"
	AUSF  NFName = "ausf"
	BSF   NFName = "bsf"
	CHF   NFName = "chf"
	N3IWF NFName = "n3iwf"
	NEF   NFName = "nef"
	NRF   NFName = "nrf"
	NSSF  NFName = "nssf"
	PCF   NFName = "pcf"
	SCP   NFName = "scp"
	SMF   NFName = "smf"
	TNGF  NFName = "tngf"
	UDM   NFName = "udm"
	UDR   NFName = "udr"
	UPF   NFName = "upf"
	WEBUI NFName = "webui"
)

// Adapter maps the global configuration onto one NF's config type T.
type Adapter[T any] interface {
	NF() NFName
	// FileName is the output file name, e.g. "amfcfg.yaml".
	FileName() string
	// Apply writes the provided global values into cfg and records every
	// field it actually changes. It must not touch fields the global block
	// does not provide.
	Apply(g *global.Global, cfg *T, r *Recorder) error
	// Validate checks that cfg is acceptable to the NF.
	Validate(cfg *T) error
}

// Unit is an Adapter bound to a concrete config, with the type erased.
type Unit struct {
	NF       NFName
	FileName string
	// Cfg is the bound config, e.g. *amffactory.Config. It is what gets
	// serialized to the output file.
	Cfg      any
	apply    func(*global.Global, *Recorder) error
	validate func() error
}

// Apply runs the bound adapter's Apply.
func (u *Unit) Apply(g *global.Global, r *Recorder) error { return u.apply(g, r) }

// Validate runs the bound adapter's Validate.
func (u *Unit) Validate() error { return u.validate() }

// Bind binds an adapter to cfg. It returns nil when cfg is nil, which means
// the NF is absent from the input and no file is generated for it.
func Bind[T any](a Adapter[T], cfg *T) *Unit {
	if cfg == nil {
		return nil
	}
	return &Unit{
		NF:       a.NF(),
		FileName: a.FileName(),
		Cfg:      cfg,
		apply:    func(g *global.Global, r *Recorder) error { return a.Apply(g, cfg, r) },
		validate: func() error { return validateCopy(a, cfg) },
	}
}

// validateCopy validates a copy of cfg decoded from its YAML serialization.
//
// NF Validate methods have side effects: AMF and SMF fill an empty
// nfInstanceId with a random UUID. Validating cfg itself would leak that
// UUID into the output file, freezing an ID that the NF is meant to generate
// at every start. Decoding the serialized bytes also means we validate
// exactly what the NF will read from disk.
func validateCopy[T any](a Adapter[T], cfg *T) error {
	cp, err := yamlutil.Clone(cfg)
	if err != nil {
		return err
	}
	return a.Validate(cp)
}

// Change is one field modification made by an adapter.
type Change struct {
	NF   NFName
	Path string
	Old  string
	New  string
}

func (c Change) String() string {
	return fmt.Sprintf("%s: %s: %q -> %q", c.NF, c.Path, c.Old, c.New)
}

// NotApplied reports a global value that needs NF-specific configuration.
// The run still succeeds unless the CLI is started with --strict.
type NotApplied struct {
	NF NFName
	// Item names what could not be applied, e.g. "NRF registration PLMN".
	Item   string
	Reason string
	// Requested is the global value that was not applied.
	Requested string
}

func (n NotApplied) String() string {
	return fmt.Sprintf("%s: %s: global %s not applied (%s)",
		n.NF, n.Item, n.Requested, n.Reason)
}

// Recorder collects the changes adapters make. Tests use it to assert that
// exactly the expected paths were modified; the CLI prints it as a summary.
type Recorder struct {
	Changes    []Change
	NotApplied []NotApplied
}

// NotApply records why a global value cannot be applied to this NF.
func (r *Recorder) NotApply(nf NFName, item, reason, requested string) {
	r.NotApplied = append(r.NotApplied, NotApplied{
		NF: nf, Item: item, Reason: reason, Requested: requested,
	})
}

// Set assigns v to *dst and records the change if the value differs.
// Unchanged assignments are not recorded.
func Set[V comparable](r *Recorder, nf NFName, path string, dst *V, v V) {
	if *dst == v {
		return
	}
	r.Changes = append(r.Changes, Change{
		NF:   nf,
		Path: path,
		Old:  changeValue(path, *dst),
		New:  changeValue(path, v),
	})
	*dst = v
}

func changeValue(path string, value any) string {
	text := fmt.Sprint(value)
	if strings.HasSuffix(path, ".url") {
		u, err := url.Parse(text)
		if err != nil {
			return "<redacted URL>"
		}
		u.User = nil
		return u.String()
	}
	return text
}
