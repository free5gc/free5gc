package generator

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/free5gc/config/cfg-generator/adapter"
	"github.com/free5gc/config/cfg-generator/global"
	"github.com/free5gc/config/cfg-generator/internal/yamlutil"
)

// Instance is an extra instance of an NF, such as amf2: a top-level block
// named <nf><n> that extends the <nf> block. It is generated to
// <nf>cfg<n>.yaml.
type Instance struct {
	// Key is the top-level key, e.g. "amf2".
	Key string
	// NF is the NF it is an instance of, e.g. "amf".
	NF string
	// Cfg is the decoded config, e.g. *amffactory.Config.
	Cfg any
	// OwnNrfCertPem is set when the block writes configuration.nrfCertPem
	// itself; that value is kept instead of the one derived from the nrf
	// block (an instance may run from another directory than the others).
	OwnNrfCertPem bool
}

// nfOf splits a top-level key into its NF and instance number: "amf" gives
// ("amf", ""), "amf2" gives ("amf", "2"). ok is false for any other key.
func nfOf(key string) (nf, n string, ok bool) {
	if supportedNFs[key] != nil {
		return key, "", true
	}
	for name := range supportedNFs {
		rest, found := strings.CutPrefix(key, name)
		if found && isInstanceNumber(rest) {
			return name, rest, true
		}
	}
	return "", "", false
}

// isInstanceNumber reports whether s is a positive number without leading
// zeros, so that each instance has exactly one key.
func isInstanceNumber(s string) bool {
	if s == "" || s[0] < '1' || s[0] > '9' {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// nfTypeOf returns the config type of a top-level NF or instance key.
func nfTypeOf(key string) reflect.Type {
	if nf, _, ok := nfOf(key); ok {
		return supportedNFs[nf]
	}
	return nil
}

// instanceFile turns the NF's file name into the instance's:
// ("amfcfg.yaml", "2") gives "amfcfg2.yaml".
func instanceFile(name, n string) string {
	return strings.TrimSuffix(name, ".yaml") + n + ".yaml"
}

// expandInstances replaces each instance block of data with its NF block
// merged with the instance block (JSON Merge Patch, as in applyOverlay), so
// an instance only writes what differs. It returns data unchanged when there
// is no instance, and which instances write their own nrfCertPem.
func expandInstances(data []byte, path string) ([]byte, map[string]bool, error) {
	root, err := documentMap(data, path)
	if err != nil {
		return nil, nil, err
	}
	own := map[string]bool{}
	expanded := false
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i].Value
		nf, n, ok := nfOf(key)
		if !ok || n == "" {
			continue
		}
		j := findKey(root, nf)
		if j < 0 {
			return nil, nil, fmt.Errorf("%s: %s extends the %s block, which is missing", path, key, nf)
		}
		patch := root.Content[i+1]
		if !isNull(patch) && patch.Kind != yaml.MappingNode {
			return nil, nil, fmt.Errorf("%s: %s must be a mapping of what differs from %s", path, key, nf)
		}
		merged := copyNode(root.Content[j+1])
		if patch.Kind == yaml.MappingNode {
			if c := findKey(patch, "configuration"); c >= 0 {
				if p := findKey(patch.Content[c+1], "nrfCertPem"); p >= 0 && !isNull(patch.Content[c+1].Content[p+1]) {
					own[key] = true
				}
			}
			mergeMap(merged, patch)
		}
		root.Content[i+1] = merged
		expanded = true
	}
	if !expanded {
		return data, own, nil
	}
	out, err := encodeNode(root)
	return out, own, err
}

// decodeInstances decodes every instance block of the expanded data into its
// NF's config type, in input order.
func decodeInstances(data []byte, path string, own map[string]bool) ([]Instance, error) {
	root, err := documentMap(data, path)
	if err != nil {
		return nil, err
	}
	var out []Instance
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i].Value
		nf, n, ok := nfOf(key)
		if !ok || n == "" {
			continue
		}
		block, err := encodeNode(root.Content[i+1])
		if err != nil {
			return nil, err
		}
		cfg := reflect.New(supportedNFs[nf].Elem()).Interface()
		if err = yamlutil.Decode(block, cfg); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", path, key, err)
		}
		out = append(out, Instance{Key: key, NF: nf, Cfg: cfg, OwnNrfCertPem: own[key]})
	}
	return out, nil
}

func copyNode(n *yaml.Node) *yaml.Node {
	c := *n
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, child := range n.Content {
		c.Content[i] = copyNode(child)
	}
	return &c
}

func encodeNode(n *yaml.Node) ([]byte, error) {
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, fmt.Errorf("encode merged input: %w", err)
	}
	return out.Bytes(), enc.Close()
}

// bindAs binds a to cfg, which must be a *T or nil. With own set the
// instance keeps its own nrfCertPem.
func bindAs[T any](a adapter.Adapter[T], cfg any, own bool) *adapter.Unit {
	c, _ := cfg.(*T)
	if own {
		a = ownNrfCertPem[T]{a}
	}
	return adapter.Bind(a, c)
}

// ownNrfCertPem applies the global values except the derived nrfCertPem.
type ownNrfCertPem[T any] struct{ adapter.Adapter[T] }

func (o ownNrfCertPem[T]) Apply(g *global.Global, cfg *T, r *adapter.Recorder) error {
	if g != nil && g.NrfCertPem != nil {
		cp := *g
		cp.NrfCertPem = nil
		g = &cp
	}
	return o.Adapter.Apply(g, cfg, r)
}
