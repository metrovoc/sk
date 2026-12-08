package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

var errCredentialsNotFound = errors.New("credentials not found, run sk auth login")

type Credentials struct {
	WorkspaceURL string `json:"workspace_url,omitempty"`
	Token        string `json:"token"`
	Cookie       string `json:"cookie"`
	DBD          string `json:"dbd,omitempty"`
	TeamID       string `json:"team_id,omitempty"`
	TeamName     string `json:"team_name,omitempty"`
	UserID       string `json:"user_id,omitempty"`
	UserName     string `json:"user_name,omitempty"`
}

func Load(account string) (Credentials, error) {
	if err := migrateLegacy(); err != nil {
		return Credentials{}, err
	}

	name, err := loadAccountName(account)
	if err != nil {
		return Credentials{}, err
	}

	path, err := accountPath(name)
	if err != nil {
		return Credentials{}, err
	}

	creds, err := readCredentials(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Credentials{}, errCredentialsNotFound
		}
		return Credentials{}, err
	}

	return creds, nil
}

func Save(account string, creds Credentials) error {
	if err := validateCredentials(creds); err != nil {
		return err
	}
	if err := migrateLegacy(); err != nil {
		return err
	}

	name, err := saveAccountName(account)
	if err != nil {
		return err
	}

	path, err := accountPath(name)
	if err != nil {
		return err
	}

	accountsDir := filepath.Dir(path)
	if err := ensureDir(accountsDir, 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}

	return writeSecureFile(path, data, 0600)
}

func Delete(account string) error {
	if err := migrateLegacy(); err != nil {
		return err
	}

	name, err := deleteAccountName(account)
	if err != nil {
		return err
	}
	if name == "" {
		return nil
	}

	path, err := accountPath(name)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	return nil
}

func List() ([]string, error) {
	if err := migrateLegacy(); err != nil {
		return nil, err
	}

	dir, err := accountsDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".json"))
	}

	sort.Strings(names)
	return names, nil
}

func Current() (string, error) {
	if err := migrateLegacy(); err != nil {
		return "", err
	}

	path, err := currentPath()
	if err != nil {
		return "", err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}

	return Slugify(string(data)), nil
}

func SetCurrent(name string) error {
	if err := migrateLegacy(); err != nil {
		return err
	}

	trimmed := strings.TrimSpace(name)
	path, err := currentPath()
	if err != nil {
		return err
	}

	if trimmed == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	current := Slugify(trimmed)
	if current == "" {
		return errors.New("account name is required")
	}

	dir := filepath.Dir(path)
	if err := ensureDir(dir, 0700); err != nil {
		return err
	}

	return writeSecureFile(path, []byte(current), 0600)
}

func Slugify(name string) string {
	trimmed := strings.TrimSpace(strings.ToLower(name))
	if trimmed == "" {
		return ""
	}

	var out strings.Builder
	lastDash := false
	for _, r := range trimmed {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			out.WriteRune(r)
			lastDash = false
		case !lastDash && out.Len() > 0:
			out.WriteByte('-')
			lastDash = true
		}
	}

	return strings.Trim(out.String(), "-")
}

func UniqueName(name string) (string, error) {
	slug := Slugify(name)
	if slug == "" {
		return "", errors.New("account name is required")
	}

	names, err := List()
	if err != nil {
		return "", err
	}

	seen := make(map[string]struct{}, len(names))
	for _, existing := range names {
		seen[existing] = struct{}{}
	}

	if _, ok := seen[slug]; !ok {
		return slug, nil
	}

	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", slug, i)
		if _, ok := seen[candidate]; !ok {
			return candidate, nil
		}
	}
}

func skDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".sk"), nil
}

func accountPath(name string) (string, error) {
	account := Slugify(name)
	if account == "" {
		return "", errors.New("account name is required")
	}

	dir, err := accountsDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, account+".json"), nil
}

func currentPath() (string, error) {
	dir, err := skDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "current"), nil
}

func accountsDir() (string, error) {
	dir, err := skDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "accounts"), nil
}

func legacyCredentialsPath() (string, error) {
	dir, err := skDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "credentials.json"), nil
}

func loadAccountName(account string) (string, error) {
	if trimmed := strings.TrimSpace(account); trimmed != "" {
		return Slugify(trimmed), nil
	}

	current, err := Current()
	if err != nil {
		return "", err
	}
	if current == "" {
		return "", errCredentialsNotFound
	}

	return current, nil
}

func saveAccountName(account string) (string, error) {
	if trimmed := strings.TrimSpace(account); trimmed != "" {
		name := Slugify(trimmed)
		if name == "" {
			return "", errors.New("account name is required")
		}
		return name, nil
	}

	current, err := Current()
	if err != nil {
		return "", err
	}
	if current == "" {
		return "", errors.New("account name is required")
	}

	return current, nil
}

func deleteAccountName(account string) (string, error) {
	if trimmed := strings.TrimSpace(account); trimmed != "" {
		return Slugify(trimmed), nil
	}

	return Current()
}

func migrateLegacy() error {
	legacyPath, err := legacyCredentialsPath()
	if err != nil {
		return err
	}

	if _, err := os.Stat(legacyPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	accountsPath, err := accountsDir()
	if err != nil {
		return err
	}

	if err := ensureDir(accountsPath, 0700); err != nil {
		return err
	}

	defaultPath := filepath.Join(accountsPath, "default.json")
	defaultValid := false
	if _, err := readCredentials(defaultPath); err == nil {
		defaultValid = true
	} else if _, statErr := os.Stat(defaultPath); statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}

	if !defaultValid {
		creds, err := readCredentials(legacyPath)
		if err != nil {
			return err
		}

		data, err := json.MarshalIndent(creds, "", "  ")
		if err != nil {
			return err
		}

		if err := writeSecureFile(defaultPath, data, 0600); err != nil {
			return err
		}
	}
	if _, err := readCredentials(defaultPath); err != nil {
		return err
	}

	current, err := currentPath()
	if err != nil {
		return err
	}
	currentValid := false
	if data, err := os.ReadFile(current); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
	} else {
		name := Slugify(string(data))
		if name != "" {
			path, err := accountPath(name)
			if err != nil {
				return err
			}
			if _, err := readCredentials(path); err == nil {
				currentValid = true
			}
		}
	}
	if !currentValid {
		if err := writeSecureFile(current, []byte("default"), 0600); err != nil {
			return err
		}
	}

	if err := os.Remove(legacyPath); err != nil {
		return err
	}

	return nil
}

func readCredentials(path string) (Credentials, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Credentials{}, err
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return Credentials{}, err
	}
	if err := validateCredentials(creds); err != nil {
		return Credentials{}, errors.New("credentials file is incomplete")
	}

	return creds, nil
}

func validateCredentials(creds Credentials) error {
	if strings.TrimSpace(creds.Token) == "" || strings.TrimSpace(creds.Cookie) == "" {
		return errors.New("token and cookie are required")
	}

	return nil
}

func ensureDir(path string, mode os.FileMode) error {
	if err := os.MkdirAll(path, mode); err != nil {
		return err
	}

	return os.Chmod(path, mode)
}

func writeSecureFile(path string, data []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".sk-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
