package search

import (
	"context"
	"encoding/json"
)

// SettingsField mirrors plugins/search/settings.Field for the host.
type SettingsField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Placeholder string `json:"placeholder,omitempty"`
	Default     string `json:"default,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
}

// SettingsSchema is returned by a sidecar for the host to render.
type SettingsSchema struct {
	Title  string          `json:"title"`
	Fields []SettingsField `json:"fields"`
}

// SettingsSchemaRPC asks the sidecar for its settings form.
func (s *Sidecar) SettingsSchemaRPC(ctx context.Context) (SettingsSchema, error) {
	raw, err := s.call(ctx, "SettingsSchema", nil)
	if err != nil {
		return SettingsSchema{}, err
	}
	var sc SettingsSchema
	if err := json.Unmarshal(raw, &sc); err != nil {
		return SettingsSchema{}, err
	}
	return sc, nil
}

// GetSettingsRPC reads the sidecar's stored values.
func (s *Sidecar) GetSettingsRPC(ctx context.Context) (map[string]string, error) {
	raw, err := s.call(ctx, "GetSettings", nil)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// SetSettingsRPC persists values inside the sidecar (its own config file).
func (s *Sidecar) SetSettingsRPC(ctx context.Context, values map[string]string) error {
	_, err := s.call(ctx, "SetSettings", map[string]any{"values": values})
	return err
}
