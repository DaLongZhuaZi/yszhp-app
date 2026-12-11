// Package system exposes the plan §4 System API: PreferencesStore
// (settings persistence + search history, key `search_history`).
//
// M0.5 verified the Preferences plugin Go-side only (smoke.go
// PreferencesSmoke): it is `github.com/egoist/mygo/plugins/preferences`
// (preferences.Get/Set over <user-data>/preferences.json), with no TS
// import and no `mygo.Use(...)` registration. The frontend therefore
// reaches it through this minimal binding, named per plan §4
// (System.GetSetting / System.SetSetting). Only history and settings
// keys live here; the JWT token never does (native Keystore/Keychain,
// plan §5).
package system

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
)

// PreferencesStore is the minimal System binding: settings + search
// history persistence only, no other methods.
type PreferencesStore struct{}

// GetSetting reads a setting value. A missing key returns "" and nil
// (not an error), so callers treat "" as "unset".
func (PreferencesStore) GetSetting(key string) (string, error) {
	var value string
	if !preferences.Get(key, &value) {
		return "", nil
	}
	return value, nil
}

// SetSetting writes a setting value.
func (PreferencesStore) SetSetting(key, value string) error {
	return preferences.Set(key, value)
}

// PickUploadFile returns a path the application can read, or empty on cancel.
func (PreferencesStore) PickUploadFile() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择上传文件"})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
