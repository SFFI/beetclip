package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// ManifestSchemaVersion is the current plugin package manifest version.
const ManifestSchemaVersion = 1

// Manifest describes a packaged search/storage sidecar plugin.
type Manifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	Proto         int    `json:"proto"`
	Kind          string `json:"kind"`
	Entry         string `json:"entry"`
	SHA256        string `json:"sha256"`
	Description   string `json:"description,omitempty"`
	Homepage      string `json:"homepage,omitempty"`
	MinAppVersion string `json:"minAppVersion,omitempty"`
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// reservedIDs are built-in backend names that must not be shadowed by imports.
var reservedIDs = map[string]bool{
	"local":       true,
	"meilisearch": true,
	"redis":       true,
}

// ReservedID reports whether id is built-in and cannot be imported.
func ReservedID(id string) bool {
	return reservedIDs[strings.ToLower(strings.TrimSpace(id))]
}

// ParseManifest decodes and validates manifest JSON (without hash/path checks).
func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("manifest json: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// LoadManifest reads path as manifest.json.
func LoadManifest(path string) (*Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseManifest(b)
}

// Validate checks required fields and basic formats (not filesystem layout).
func (m *Manifest) Validate() error {
	if m == nil {
		return fmt.Errorf("manifest is nil")
	}
	if m.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("unsupported schemaVersion %d (want %d)", m.SchemaVersion, ManifestSchemaVersion)
	}
	if !idRe.MatchString(m.ID) {
		return fmt.Errorf("invalid id %q", m.ID)
	}
	if ReservedID(m.ID) {
		return fmt.Errorf("id %q is reserved for a built-in backend", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("version is required")
	}
	if m.Proto <= 0 {
		return fmt.Errorf("proto must be > 0")
	}
	if m.Kind != "search" {
		return fmt.Errorf("kind must be %q", "search")
	}
	if err := safeRelPath(m.Entry); err != nil {
		return fmt.Errorf("entry: %w", err)
	}
	if !looksLikePE(m.Entry) {
		return fmt.Errorf("entry must be a .exe file on Windows")
	}
	if len(m.SHA256) != 64 || !isHex(m.SHA256) {
		return fmt.Errorf("sha256 must be 64 hex chars")
	}
	return nil
}

// EntrySlash returns entry with forward slashes.
func (m *Manifest) EntrySlash() string {
	return strings.ReplaceAll(m.Entry, `\`, "/")
}

func looksLikePE(rel string) bool {
	return strings.HasSuffix(strings.ToLower(rel), ".exe")
}

func isHex(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
