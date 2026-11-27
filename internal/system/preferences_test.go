package system

import (
	"testing"

	"github.com/egoist/mygo/plugins/preferences"
)

// TestPreferencesStoreRoundTrip pins the M1 System binding: a value
// written with SetSetting reads back with GetSetting, and a missing key
// yields "" with no error. Keys are test-only and deleted afterwards.
func TestPreferencesStoreRoundTrip(t *testing.T) {
	st := PreferencesStore{}
	const key = "m1_test_search_history"
	const want = `["\u9ad8\u6570","\u7ebf\u4ee3"]`
	t.Cleanup(func() { _ = preferences.Delete(key) })

	if err := st.SetSetting(key, want); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	got, err := st.GetSetting(key)
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if got != want {
		t.Fatalf("GetSetting = %q, want %q", got, want)
	}
}

func TestPreferencesStoreMissingKey(t *testing.T) {
	st := PreferencesStore{}
	got, err := st.GetSetting("m1_test_missing_key_xyz")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if got != "" {
		t.Fatalf("GetSetting(missing) = %q, want %q", got, "")
	}
}
