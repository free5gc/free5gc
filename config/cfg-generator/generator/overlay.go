package generator

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// applyOverlay merges overlay into the integrated input base and keeps only
// `global` and the NF blocks the overlay names, so only those NFs are
// generated.
//
// The merge follows JSON Merge Patch (RFC 7386): maps merge recursively,
// any other value (including a list) replaces the base value, null removes
// the key, and a key base lacks is added. The overlay may patch `global`
// too. Each NF block it names must exist in base. Typos are not caught
// here: Load rejects unknown keys in the merged input (unknownNFKeys for NF
// blocks, the strict decode for global).
//
// It works on yaml.v3 nodes, which keep each scalar's original text: a
// generic decode would turn an unquoted sd 010203 into the number 4227.
func applyOverlay(base []byte, basePath, overlayPath string) ([]byte, error) {
	overlay, err := os.ReadFile(overlayPath)
	if err != nil {
		return nil, err
	}
	baseRoot, err := documentMap(base, basePath)
	if err != nil {
		return nil, err
	}
	patchRoot, err := documentMap(overlay, overlayPath)
	if err != nil {
		return nil, err
	}
	keep := map[string]bool{"global": true}
	var errs []error
	for i := 0; i < len(patchRoot.Content); i += 2 {
		name := patchRoot.Content[i].Value
		switch {
		case name == "global":
		case supportedNFs[name] == nil:
			errs = append(errs, fmt.Errorf("%s: unsupported top-level key %q", overlayPath, name))
		case findKey(baseRoot, name) < 0:
			errs = append(errs, fmt.Errorf("%s: %s: no such NF block in %s", overlayPath, name, basePath))
		default:
			keep[name] = true
		}
	}
	if len(keep) == 1 && len(errs) == 0 {
		errs = append(errs, fmt.Errorf("%s: overlay names no NF block", overlayPath))
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	mergeMap(baseRoot, patchRoot)

	kept := baseRoot.Content[:0]
	for i := 0; i < len(baseRoot.Content); i += 2 {
		if keep[baseRoot.Content[i].Value] {
			kept = append(kept, baseRoot.Content[i], baseRoot.Content[i+1])
		}
	}
	baseRoot.Content = kept

	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err = enc.Encode(baseRoot); err != nil {
		return nil, fmt.Errorf("encode merged input: %w", err)
	}
	return out.Bytes(), enc.Close()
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
