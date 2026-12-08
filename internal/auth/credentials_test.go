package auth

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	input := Credentials{
		Token:    "xoxc-test",
		Cookie:   "xoxd-test",
		DBD:      "dbd-test",
		TeamID:   "T123",
		TeamName: "Acme Corp",
		UserID:   "U123",
		UserName: "alice",
	}
	if err := Save("Acme Corp", input); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if err := SetCurrent("Acme Corp"); err != nil {
		t.Fatalf("set current failed: %v", err)
	}

	got, err := Load("")
	if err != nil {
		t.Fatalf("load current failed: %v", err)
	}
	if got != input {
		t.Fatalf("unexpected current credentials: %+v", got)
	}

	updated := input
	updated.UserName = "bob"
	if err := Save("", updated); err != nil {
		t.Fatalf("save current failed: %v", err)
	}

	named, err := Load("acme-corp")
	if err != nil {
		t.Fatalf("load named failed: %v", err)
	}
	if named != updated {
		t.Fatalf("unexpected named credentials: %+v", named)
	}
}

func TestLoadMissingFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	_, err := Load("")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "credentials not found") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSavePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits not reliable on windows")
	}

	t.Setenv("HOME", t.TempDir())

	input := Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	if err := Save("default", input); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if err := SetCurrent("default"); err != nil {
		t.Fatalf("set current failed: %v", err)
	}

	accountsPath, err := accountsDir()
	if err != nil {
		t.Fatalf("accountsDir failed: %v", err)
	}
	accountFile, err := accountPath("default")
	if err != nil {
		t.Fatalf("accountPath failed: %v", err)
	}
	currentFile, err := currentPath()
	if err != nil {
		t.Fatalf("currentPath failed: %v", err)
	}

	accountsInfo, err := os.Stat(accountsPath)
	if err != nil {
		t.Fatalf("stat accounts dir failed: %v", err)
	}
	if accountsInfo.Mode().Perm() != 0700 {
		t.Fatalf("unexpected accounts dir perms: %v", accountsInfo.Mode().Perm())
	}

	accountInfo, err := os.Stat(accountFile)
	if err != nil {
		t.Fatalf("stat account file failed: %v", err)
	}
	if accountInfo.Mode().Perm() != 0600 {
		t.Fatalf("unexpected account file perms: %v", accountInfo.Mode().Perm())
	}

	currentInfo, err := os.Stat(currentFile)
	if err != nil {
		t.Fatalf("stat current file failed: %v", err)
	}
	if currentInfo.Mode().Perm() != 0600 {
		t.Fatalf("unexpected current file perms: %v", currentInfo.Mode().Perm())
	}
}

func TestDeleteCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	input := Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	if err := Save("default", input); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if err := Delete("default"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := Load("default"); err == nil {
		t.Fatal("expected error after delete")
	}
}

func TestDeleteMissingCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if err := Delete("missing"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if err := Delete(""); err != nil {
		t.Fatalf("delete current failed: %v", err)
	}
}

func TestList(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	names, err := List()
	if err != nil {
		t.Fatalf("list empty failed: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("expected no accounts, got: %v", names)
	}

	if err := Save("Personal", Credentials{Token: "xoxc-1", Cookie: "xoxd-1"}); err != nil {
		t.Fatalf("save personal failed: %v", err)
	}
	names, err = List()
	if err != nil {
		t.Fatalf("list one failed: %v", err)
	}
	if !slices.Equal(names, []string{"personal"}) {
		t.Fatalf("unexpected one-account list: %v", names)
	}

	if err := Save("Acme Corp", Credentials{Token: "xoxc-2", Cookie: "xoxd-2"}); err != nil {
		t.Fatalf("save acme failed: %v", err)
	}
	if err := Save("Zeta", Credentials{Token: "xoxc-3", Cookie: "xoxd-3"}); err != nil {
		t.Fatalf("save zeta failed: %v", err)
	}

	names, err = List()
	if err != nil {
		t.Fatalf("list many failed: %v", err)
	}
	want := []string{"acme-corp", "personal", "zeta"}
	if !slices.Equal(names, want) {
		t.Fatalf("unexpected accounts: got %v want %v", names, want)
	}
}

func TestCurrentAndSetCurrent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	current, err := Current()
	if err != nil {
		t.Fatalf("current failed: %v", err)
	}
	if current != "" {
		t.Fatalf("expected empty current, got %q", current)
	}

	if err := SetCurrent("Acme Corp"); err != nil {
		t.Fatalf("set current failed: %v", err)
	}

	current, err = Current()
	if err != nil {
		t.Fatalf("current failed: %v", err)
	}
	if current != "acme-corp" {
		t.Fatalf("unexpected current: %q", current)
	}

	path, err := currentPath()
	if err != nil {
		t.Fatalf("currentPath failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read current failed: %v", err)
	}
	if strings.TrimSpace(string(data)) != "acme-corp" {
		t.Fatalf("unexpected current file contents: %q", string(data))
	}

	if err := SetCurrent(""); err != nil {
		t.Fatalf("clear current failed: %v", err)
	}
	current, err = Current()
	if err != nil {
		t.Fatalf("current after clear failed: %v", err)
	}
	if current != "" {
		t.Fatalf("expected cleared current, got %q", current)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected current file removed, got %v", err)
	}
}

func TestMigrationFromLegacyCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	legacyPath, err := legacyCredentialsPath()
	if err != nil {
		t.Fatalf("legacyCredentialsPath failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	legacy := []byte(`{"token":"xoxc-legacy","cookie":"xoxd-legacy"}`)
	if err := os.WriteFile(legacyPath, legacy, 0600); err != nil {
		t.Fatalf("write legacy failed: %v", err)
	}

	got, err := Load("")
	if err != nil {
		t.Fatalf("load after migration failed: %v", err)
	}
	if got.Token != "xoxc-legacy" || got.Cookie != "xoxd-legacy" {
		t.Fatalf("unexpected migrated credentials: %+v", got)
	}

	current, err := Current()
	if err != nil {
		t.Fatalf("current failed: %v", err)
	}
	if current != "default" {
		t.Fatalf("unexpected current account: %q", current)
	}

	names, err := List()
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if !slices.Equal(names, []string{"default"}) {
		t.Fatalf("unexpected migrated accounts: %v", names)
	}

	defaultPath, err := accountPath("default")
	if err != nil {
		t.Fatalf("accountPath failed: %v", err)
	}
	if _, err := os.Stat(defaultPath); err != nil {
		t.Fatalf("expected migrated account file: %v", err)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy file removed, got %v", err)
	}
}

func TestMigrationResumesWithExistingAccountsDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	legacyPath, err := legacyCredentialsPath()
	if err != nil {
		t.Fatalf("legacyCredentialsPath failed: %v", err)
	}
	accountsPath, err := accountsDir()
	if err != nil {
		t.Fatalf("accountsDir failed: %v", err)
	}
	if err := os.MkdirAll(accountsPath, 0700); err != nil {
		t.Fatalf("mkdir accounts failed: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"token":"xoxc-legacy","cookie":"xoxd-legacy"}`), 0600); err != nil {
		t.Fatalf("write legacy failed: %v", err)
	}

	got, err := Load("")
	if err != nil {
		t.Fatalf("load after resumed migration failed: %v", err)
	}
	if got.Token != "xoxc-legacy" || got.Cookie != "xoxd-legacy" {
		t.Fatalf("unexpected migrated credentials: %+v", got)
	}

	current, err := Current()
	if err != nil {
		t.Fatalf("current failed: %v", err)
	}
	if current != "default" {
		t.Fatalf("unexpected current account: %q", current)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy file removed, got %v", err)
	}
}

func TestMigrationRepairsCorruptDefaultAccount(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	legacyPath, err := legacyCredentialsPath()
	if err != nil {
		t.Fatalf("legacyCredentialsPath failed: %v", err)
	}
	accountsPath, err := accountsDir()
	if err != nil {
		t.Fatalf("accountsDir failed: %v", err)
	}
	if err := os.MkdirAll(accountsPath, 0700); err != nil {
		t.Fatalf("mkdir accounts failed: %v", err)
	}
	defaultPath := filepath.Join(accountsPath, "default.json")
	if err := os.WriteFile(defaultPath, []byte(`{"token":"broken"`), 0600); err != nil {
		t.Fatalf("write corrupt default failed: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"token":"xoxc-legacy","cookie":"xoxd-legacy"}`), 0600); err != nil {
		t.Fatalf("write legacy failed: %v", err)
	}

	got, err := Load("")
	if err != nil {
		t.Fatalf("load after repair failed: %v", err)
	}
	if got.Token != "xoxc-legacy" || got.Cookie != "xoxd-legacy" {
		t.Fatalf("unexpected repaired credentials: %+v", got)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy file removed, got %v", err)
	}
}

func TestMigrationRepairsBrokenCurrentFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	legacyPath, err := legacyCredentialsPath()
	if err != nil {
		t.Fatalf("legacyCredentialsPath failed: %v", err)
	}
	accountsPath, err := accountsDir()
	if err != nil {
		t.Fatalf("accountsDir failed: %v", err)
	}
	currentFile, err := currentPath()
	if err != nil {
		t.Fatalf("currentPath failed: %v", err)
	}
	if err := os.MkdirAll(accountsPath, 0700); err != nil {
		t.Fatalf("mkdir accounts failed: %v", err)
	}
	if err := os.WriteFile(currentFile, []byte("defa"), 0600); err != nil {
		t.Fatalf("write broken current failed: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"token":"xoxc-legacy","cookie":"xoxd-legacy"}`), 0600); err != nil {
		t.Fatalf("write legacy failed: %v", err)
	}

	got, err := Load("")
	if err != nil {
		t.Fatalf("load after current repair failed: %v", err)
	}
	if got.Token != "xoxc-legacy" || got.Cookie != "xoxd-legacy" {
		t.Fatalf("unexpected repaired credentials: %+v", got)
	}

	current, err := Current()
	if err != nil {
		t.Fatalf("current failed: %v", err)
	}
	if current != "default" {
		t.Fatalf("unexpected current account: %q", current)
	}
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"Acme Corp":          "acme-corp",
		"  ACME   Corp  ":    "acme-corp",
		"Acme_Corp!":         "acme-corp",
		"personal/workspace": "personal-workspace",
		"hello...world":      "hello-world",
		"123 Team":           "123-team",
		"---":                "",
		"   ":                "",
	}

	for input, want := range tests {
		if got := Slugify(input); got != want {
			t.Fatalf("unexpected slug for %q: got %q want %q", input, got, want)
		}
	}
}

func TestUniqueNameDeduplicates(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	name, err := UniqueName("Acme Corp")
	if err != nil {
		t.Fatalf("unique name failed: %v", err)
	}
	if name != "acme-corp" {
		t.Fatalf("unexpected first name: %q", name)
	}

	if err := Save(name, Credentials{Token: "xoxc-1", Cookie: "xoxd-1"}); err != nil {
		t.Fatalf("save first account failed: %v", err)
	}

	name, err = UniqueName("Acme Corp")
	if err != nil {
		t.Fatalf("unique name failed: %v", err)
	}
	if name != "acme-corp-2" {
		t.Fatalf("unexpected second name: %q", name)
	}

	if err := Save(name, Credentials{Token: "xoxc-2", Cookie: "xoxd-2"}); err != nil {
		t.Fatalf("save second account failed: %v", err)
	}

	name, err = UniqueName("Acme Corp")
	if err != nil {
		t.Fatalf("unique name failed: %v", err)
	}
	if name != "acme-corp-3" {
		t.Fatalf("unexpected third name: %q", name)
	}
}
