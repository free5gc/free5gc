package generator

import (
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// applyOverlay merges overlay into the integrated input base and returns the
// merged input with the blocks the overlay names, which are the only ones
// generated. The other blocks stay in the input: they are still the anchor
// of value mapping and the source of derived values.
//
// The merge follows JSON Merge Patch (RFC 7386): maps merge recursively,
// any other value (including a list) replaces the base value, null removes
// the key, and a key base lacks is added. The overlay may patch `global`
// too. Each NF block it names must exist in base; an instance block (amf2)
// needs its NF block, and one that base lacks is added as written, nulls
// included, because it is merged onto its NF block later. Typos are not caught here: Load rejects unknown keys
// in the merged input (unknownNFKeys for NF blocks, the strict decode for
// global).
//
// It works on yaml.v3 nodes, which keep each scalar's original text: a
// generic decode would turn an unquoted sd 010203 into the number 4227.
func applyOverlay(base []byte, basePath, overlayPath string) ([]byte, map[string]bool, error) {
	overlay, err := os.ReadFile(overlayPath)
	if err != nil {
		return nil, nil, err
	}
	baseRoot, err := documentMap(base, basePath)
	if err != nil {
		return nil, nil, err
	}
	patchRoot, err := documentMap(overlay, overlayPath)
	if err != nil {
		return nil, nil, err
	}
	outputs := map[string]bool{}
	var errs []error
	for i := 0; i < len(patchRoot.Content); i += 2 {
		name := patchRoot.Content[i].Value
		nf, n, ok := nfOf(name)
		switch {
		case name == "global":
		case !ok:
			errs = append(errs, fmt.Errorf("%s: unsupported top-level key %q", overlayPath, name))
		case n == "" && findKey(baseRoot, name) < 0:
			errs = append(errs, fmt.Errorf("%s: %s: no such NF block in %s", overlayPath, name, basePath))
		case n != "" && findKey(baseRoot, nf) < 0:
			errs = append(errs, fmt.Errorf("%s: %s extends the %s block, which %s lacks", overlayPath, name, nf, basePath))
		default:
			outputs[name] = true
		}
	}
	if len(outputs) == 0 && len(errs) == 0 {
		errs = append(errs, fmt.Errorf("%s: overlay names no NF block", overlayPath))
	}
	if len(errs) > 0 {
		return nil, nil, errors.Join(errs...)
	}
	// An instance block is itself a patch of its NF block: one the base lacks
	// is added as written, nulls included, so that expandInstances can still
	// remove keys of the NF block with them.
	rest := &yaml.Node{Kind: yaml.MappingNode}
	for i := 0; i < len(patchRoot.Content); i += 2 {
		key, value := patchRoot.Content[i], patchRoot.Content[i+1]
		if _, n, _ := nfOf(key.Value); n != "" && findKey(baseRoot, key.Value) < 0 {
			baseRoot.Content = append(baseRoot.Content, key, value)
			continue
		}
		rest.Content = append(rest.Content, key, value)
	}
	mergeMap(baseRoot, rest)
	out, err := encodeNode(baseRoot)
	return out, outputs, err
}

// documentMap parses data and returns its top-level mapping.
func documentMap(data []byte, path string) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: top level must be a mapping", path)
	}
	return root, nil
}

// mergeMap applies the mapping patch to the mapping base in place.
func mergeMap(base, patch *yaml.Node) {
	for i := 0; i < len(patch.Content); i += 2 {
		key, value := patch.Content[i], patch.Content[i+1]
		j := findKey(base, key.Value)
		switch {
		case isNull(value):
			if j >= 0 {
				base.Content = append(base.Content[:j], base.Content[j+2:]...)
			}
		case j < 0:
			base.Content = append(base.Content, key, withoutNulls(value))
		case value.Kind == yaml.MappingNode && base.Content[j+1].Kind == yaml.MappingNode:
			mergeMap(base.Content[j+1], value)
		default:
			base.Content[j+1] = withoutNulls(value)
		}
	}
}

// withoutNulls drops the null-valued keys of a mapping that is added or
// replaces a non-mapping value: as in RFC 7386, null in a patch never ends
// up in the result.
func withoutNulls(n *yaml.Node) *yaml.Node {
	if n.Kind != yaml.MappingNode {
		return n
	}
	out := &yaml.Node{Kind: n.Kind, Tag: n.Tag, Style: n.Style}
	mergeMap(out, n)
	return out
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func findKey(m *yaml.Node, key string) int {
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}
