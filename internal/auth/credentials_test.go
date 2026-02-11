package auth

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("HOME", temp)

	input := Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	if err := Save(input); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if got != input {
		t.Fatalf("unexpected credentials: %+v", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("HOME", temp)

	_, err := Load()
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

	temp := t.TempDir()
	t.Setenv("HOME", temp)

	input := Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	if err := Save(input); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	credPath, err := credentialsPath()
	if err != nil {
		t.Fatalf("credentialsPath failed: %v", err)
	}

	dirInfo, err := os.Stat(filepath.Dir(credPath))
	if err != nil {
		t.Fatalf("stat dir failed: %v", err)
	}
	if dirInfo.Mode().Perm() != 0700 {
		t.Fatalf("unexpected dir perms: %v", dirInfo.Mode().Perm())
	}

	fileInfo, err := os.Stat(credPath)
	if err != nil {
		t.Fatalf("stat file failed: %v", err)
	}
	if fileInfo.Mode().Perm() != 0600 {
		t.Fatalf("unexpected file perms: %v", fileInfo.Mode().Perm())
	}
}

func TestDeleteCredentials(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("HOME", temp)

	input := Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	if err := Save(input); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if err := Delete(); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected error after delete")
	}
}

func TestDeleteMissingCredentials(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("HOME", temp)

	if err := Delete(); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
}
