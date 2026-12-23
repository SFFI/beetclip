package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// InstalledPlugin is one imported plugin record in imported.json.
type InstalledPlugin struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	Proto       int       `json:"proto"`
	EntryRel    string    `json:"entryRel"` // relative to Dir
	Dir         string    `json:"dir"`      // absolute install dir
	SHA256      string    `json:"sha256"`
	InstalledAt time.Time `json:"installedAt"`
	Source      string    `json:"source"` // "import"
}

// Inventory is the imported plugin list file.
type Inventory struct {
	Plugins []InstalledPlugin `json:"plugins"`
}

// inventoryPath returns path to imported.json under pluginsRoot
// (typically {UserData}/plugins).
func inventoryPath(pluginsRoot string) string {
	return filepath.Join(pluginsRoot, "imported.json")
}

// LoadInventory reads inventory; missing file → empty list.
func LoadInventory(pluginsRoot string) (*Inventory, error) {
	inv := &Inventory{}
	b, err := os.ReadFile(inventoryPath(pluginsRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return inv, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, inv); err != nil {
		return nil, fmt.Errorf("imported.json: %w", err)
	}
	return inv, nil
}

// SaveInventory writes inventory atomically-ish.
func SaveInventory(pluginsRoot string, inv *Inventory) error {
	if inv == nil {
		inv = &Inventory{}
	}
	if err := os.MkdirAll(pluginsRoot, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return err
	}
	tmp := inventoryPath(pluginsRoot) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, inventoryPath(pluginsRoot))
}

// Upsert replaces or appends a plugin record by id.
func (inv *Inventory) Upsert(p InstalledPlugin) {
	for i := range inv.Plugins {
		if inv.Plugins[i].ID == p.ID {
			inv.Plugins[i] = p
			return
		}
	}
	inv.Plugins = append(inv.Plugins, p)
	sort.Slice(inv.Plugins, func(i, j int) bool {
		return inv.Plugins[i].ID < inv.Plugins[j].ID
	})
}

// Remove deletes id; returns true if found.
func (inv *Inventory) Remove(id string) bool {
	for i := range inv.Plugins {
		if inv.Plugins[i].ID == id {
			inv.Plugins = append(inv.Plugins[:i], inv.Plugins[i+1:]...)
			return true
		}
	}
	return false
}

// Get returns record by id.
func (inv *Inventory) Get(id string) (InstalledPlugin, bool) {
	for _, p := range inv.Plugins {
		if p.ID == id {
			return p, true
		}
	}
	return InstalledPlugin{}, false
}
