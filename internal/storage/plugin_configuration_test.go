package storage

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestPluginConfigurationUsesRevisionAndRejectsStaleWrites(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_, revision, err := store.GetPluginConfiguration("minecraft-java")
	if err != nil || revision != 0 {
		t.Fatalf("initial configuration: revision=%d err=%v", revision, err)
	}
	if err = store.UpdatePluginGlobalConfiguration("minecraft-java", revision, json.RawMessage(`{"curseforgeKey":"secret"}`)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []json.RawMessage{json.RawMessage(`null`), json.RawMessage(`[]`), json.RawMessage(`{`)} {
		if err = store.UpdatePluginGlobalConfiguration("minecraft-java", 1, invalid); err == nil {
			t.Fatalf("invalid object configuration accepted: %s", invalid)
		}
	}
	if err = store.UpdatePluginGlobalConfiguration("minecraft-java", revision, json.RawMessage(`{}`)); !errors.Is(err, ErrStalePluginConfiguration) {
		t.Fatalf("stale write error = %v", err)
	}
	got, revision, err := store.GetPluginConfiguration("minecraft-java")
	if err != nil || revision != 1 || string(got) != `{"curseforgeKey":"secret"}` {
		t.Fatalf("configuration was overwritten: %s revision=%d err=%v", got, revision, err)
	}
}

func TestLegacySettingMigratesOnceWithoutOverwritingExistingPluginValue(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.SetSetting("curseforge_api_key", "  legacy-secret  "); err != nil {
		t.Fatal(err)
	}
	if err = store.MigrateSettingToPluginConfiguration("curseforge_api_key", "minecraft-java", "curseforgeKey"); err != nil {
		t.Fatal(err)
	}
	configuration, revision, err := store.GetPluginConfiguration("minecraft-java")
	if err != nil || revision != 1 || string(configuration) != `{"curseforgeKey":"legacy-secret"}` {
		t.Fatalf("migration result: %s revision=%d err=%v", configuration, revision, err)
	}
	if _, err = store.GetSetting("curseforge_api_key"); err == nil {
		t.Fatal("legacy secret remains after successful migration")
	}
	if err = store.MigrateSettingToPluginConfiguration("curseforge_api_key", "minecraft-java", "curseforgeKey"); err != nil {
		t.Fatal(err)
	}
	configurationAgain, revisionAgain, err := store.GetPluginConfiguration("minecraft-java")
	if err != nil || revisionAgain != revision || string(configurationAgain) != string(configuration) {
		t.Fatalf("repeat migration changed value: %s revision=%d err=%v", configurationAgain, revisionAgain, err)
	}

	if err = store.SetSetting("curseforge_api_key", "second-secret"); err != nil {
		t.Fatal(err)
	}
	if err = store.UpdatePluginGlobalConfiguration("minecraft-java", revision, json.RawMessage(`{"curseforgeKey":"new-secret"}`)); err != nil {
		t.Fatal(err)
	}
	if err = store.MigrateSettingToPluginConfiguration("curseforge_api_key", "minecraft-java", "curseforgeKey"); !errors.Is(err, ErrPluginConfigurationConflict) {
		t.Fatalf("conflicting migration error = %v", err)
	}
	if old, err := store.GetSetting("curseforge_api_key"); err != nil || old != "second-secret" {
		t.Fatalf("conflicting old value was not retained: %q err=%v", old, err)
	}
}
