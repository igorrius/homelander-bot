package domain

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// PermissionText is a core permission's name and description as the panel shows them.
type PermissionText struct{ Name, Description string }

// LoadPermissionTexts reads the core permissions' names and descriptions from the panel's texts of locale
// (<locale>.json in web: admin.perm.<key>.name and .description), so an agent reads the same names as the panel with
// no second copy (D4). Every catalog key must have both.
func LoadPermissionTexts(web fs.FS, locale string) (map[Permission]PermissionText, error) {
	raw, err := fs.ReadFile(web, locale+".json")
	if err != nil {
		return nil, fmt.Errorf("permission texts %s: %w", locale, err)
	}
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, fmt.Errorf("permission texts %s: %w", locale, err)
	}
	flat := map[string]string{}
	flatten(tree, "", flat)
	out := make(map[Permission]PermissionText, len(PermissionCatalog))
	for _, d := range PermissionCatalog {
		base := "admin.perm." + string(d.Key) + "."
		t := PermissionText{Name: strings.TrimSpace(flat[base+"name"]), Description: strings.TrimSpace(flat[base+"description"])}
		if t.Name == "" || t.Description == "" {
			return nil, fmt.Errorf("permission texts %s: %s has no name or description", locale, d.Key)
		}
		out[d.Key] = t
	}
	return out, nil
}
