package generator

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	yamlv2 "gopkg.in/yaml.v2"
	"gopkg.in/yaml.v3"
)

// unknownNFKeys reports keys in the NF blocks of data that the NF's config
// type has no field for. NF loaders decode leniently and ignore such keys,
// so a typo would silently fall back to a default; the generator would also
// drop the key from its output. Keys are matched the way yaml.v2 matches
// them (the yaml tag name, else the lowercased field name).
func unknownNFKeys(data []byte, source string) ([]error, error) {
	root, err := documentMap(data, source)
	if err != nil {
		return nil, err
	}
	types := supportedNFs
	var paths []string
	for i := 0; i < len(root.Content); i += 2 {
		name := root.Content[i].Value
		if t, ok := types[name]; ok {
			paths = append(paths, unknownKeys(root.Content[i+1], t, name)...)
		}
	}
	sort.Strings(paths)
	errs := make([]error, 0, len(paths))
	for _, p := range paths {
		errs = append(errs, fmt.Errorf("%s: unknown key %s: the NF does not read it; fix or remove it", source, p))
	}
	return errs, nil
}

// nfTypes maps each NF key of Input to its config type.
func nfTypes() map[string]reflect.Type {
	types := map[string]reflect.Type{}
	t := reflect.TypeOf(Input{})
	for i := 0; i < t.NumField(); i++ {
		name, _ := yamlName(t.Field(i))
		if name != "global" {
			types[name] = t.Field(i).Type
		}
	}
	return types
}

var unmarshalerType = reflect.TypeOf((*yamlv2.Unmarshaler)(nil)).Elem()

func unknownKeys(node *yaml.Node, t reflect.Type, path string) []string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if node.Kind == yaml.AliasNode || reflect.PointerTo(t).Implements(unmarshalerType) {
		return nil
	}
	var out []string
	switch {
	case t.Kind() == reflect.Struct && node.Kind == yaml.MappingNode:
		fields, anyKey := structFields(t)
		if anyKey {
			return nil
		}
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i].Value
			if key == "<<" {
				continue
			}
			at := path + "." + key
			if ft, ok := fields[key]; ok {
				out = append(out, unknownKeys(node.Content[i+1], ft, at)...)
			} else {
				out = append(out, at)
			}
		}
	case t.Kind() == reflect.Map && node.Kind == yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			out = append(out, unknownKeys(node.Content[i+1], t.Elem(), path+"."+node.Content[i].Value)...)
		}
	case (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && node.Kind == yaml.SequenceNode:
		for i, item := range node.Content {
			out = append(out, unknownKeys(item, t.Elem(), fmt.Sprintf("%s[%d]", path, i))...)
		}
	}
	return out
}

// structFields returns the yaml keys of t's fields, following inline
// structs. anyKey is true when an inline map accepts every key.
func structFields(t reflect.Type) (fields map[string]reflect.Type, anyKey bool) {
	fields = map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" && !f.Anonymous {
			continue // unexported
		}
		name, inline := yamlName(f)
		if name == "-" {
			continue
		}
		if inline {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Map {
				return nil, true
			}
			sub, any := structFields(ft)
			if any {
				return nil, true
			}
			for k, v := range sub {
				fields[k] = v
			}
			continue
		}
		fields[name] = f.Type
	}
	return fields, false
}

// yamlName returns the key yaml.v2 uses for f and whether f is inline.
func yamlName(f reflect.StructField) (string, bool) {
	tag := f.Tag.Get("yaml")
	parts := strings.Split(tag, ",")
	inline := false
	for _, p := range parts[1:] {
		if p == "inline" {
			inline = true
		}
	}
	if parts[0] != "" {
		return parts[0], inline
	}
	return strings.ToLower(f.Name), inline
}
