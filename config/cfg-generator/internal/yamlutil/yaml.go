// Package yamlutil owns the generator's YAML decoding and serialization.
package yamlutil

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v2"
)

// ReadStrict reads once and checks the typed envelope before NF decoding.
// The caller can inspect the envelope's inline map for unsupported NF names.
func ReadStrict(path string, envelope any) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		err = DecodeStrict(data, path, envelope)
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// DecodeStrict checks data, named name in errors, against the typed envelope.
func DecodeStrict(data []byte, name string, envelope any) error {
	if err := yaml.UnmarshalStrict(data, envelope); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Decode uses the same lenient yaml.v2 semantics as the NF loaders.
func Decode(data []byte, dst any) error { return yaml.Unmarshal(data, dst) }

// Encode preserves typed strings and optionally drops non-config root fields.
func Encode(value any, omit ...string) (out []byte, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			out, err = nil, fmt.Errorf("marshal: %v", recovered)
		}
	}()
	data, err := yaml.Marshal(value)
	if err != nil || len(omit) == 0 {
		return data, err
	}
	var doc yaml.MapSlice
	if err = yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("re-decode generated yaml: %w", err)
	}
	kept := doc[:0]
	for _, item := range doc {
		drop := false
		for _, key := range omit {
			if item.Key == key {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, item)
		}
	}
	return yaml.Marshal(kept)
}

// Clone gives validators a copy so their defaults cannot leak into output.
func Clone[T any](value *T) (*T, error) {
	data, err := Encode(value)
	if err != nil {
		return nil, fmt.Errorf("serialize for validation: %w", err)
	}
	copy := new(T)
	if err = Decode(data, copy); err != nil {
		return nil, fmt.Errorf("decode for validation: %w", err)
	}
	return copy, nil
}
