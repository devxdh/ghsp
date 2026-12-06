// Package store manages flat-file local storage for archived pull requests, issues, diffs, and assets.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const EnvDir = "GHSP_DIR"

// ResolveRoot determines the archive storage root using precedence:
// --dir flag > GHSP_DIR > $XDG_DATA_HOME/ghsp > ~/.local/share/ghsp.
func ResolveRoot(flagDir string) (string, error) {
	if strings.TrimSpace(flagDir) != "" {
		return filepath.Abs(flagDir)
	}
	if env := strings.TrimSpace(os.Getenv(EnvDir)); env != "" {
		return filepath.Abs(env)
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "ghsp"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "ghsp"), nil
}

// ItemDir returns the storage directory for a specific PR or issue:
// <root>/<owner>/<repo>/pull/<number> or <root>/<owner>/<repo>/issue/<number>.
func ItemDir(root, owner, repo string, kind ItemKind, number int) string {
	group := "issue"
	if kind == KindPR {
		group = "pull"
	}
	return filepath.Join(root, owner, repo, group, strconv.Itoa(number))
}

// SaveItem atomically writes item.json for an archived PR or issue.
func SaveItem(root string, item *ArchivedItem) error {
	dir := ItemDir(root, item.Owner, item.Repo, item.Kind, item.Number)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create item dir: %w", err)
	}
	data, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal item.json: %w", err)
	}
	data = append(data, '\n')
	return writeAtomic(filepath.Join(dir, "item.json"), data)
}

// LoadItem reads item.json from disk for a specific PR or issue.
func LoadItem(root, owner, repo string, kind ItemKind, number int) (*ArchivedItem, error) {
	path := filepath.Join(ItemDir(root, owner, repo, kind, number), "item.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var item ArchivedItem
	if err := json.Unmarshal(data, &item); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &item, nil
}

// ListItems walks the archive root (or a single owner/repo) and returns saved items
// matching kind and optional author, sorted newest first.
func ListItems(root, owner, repo string, kind ItemKind, author string) ([]*ArchivedItem, error) {
	var searchBase string
	switch {
	case owner != "" && repo != "":
		searchBase = filepath.Join(root, owner, repo)
	case owner != "":
		searchBase = filepath.Join(root, owner)
	default:
		searchBase = root
	}

	// Missing directory simply means nothing has been archived yet.
	if _, err := os.Stat(searchBase); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	group := "issue"
	if kind == KindPR {
		group = "pull"
	}
	var items []*ArchivedItem
	err := filepath.WalkDir(searchBase, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		// Match folders shaped like .../<group>/<number>.
		if filepath.Base(filepath.Dir(path)) != group {
			return nil
		}
		if _, parseErr := strconv.Atoi(d.Name()); parseErr != nil {
			return nil
		}
		itemPath := filepath.Join(path, "item.json")
		data, readErr := os.ReadFile(itemPath)
		if readErr != nil {
			return nil
		}
		var item ArchivedItem
		if jsonErr := json.Unmarshal(data, &item); jsonErr != nil {
			return nil
		}
		if author != "" && !strings.EqualFold(item.Author, author) {
			return filepath.SkipDir
		}
		items = append(items, &item)
		return filepath.SkipDir // No need to walk into commits/ or assets/.
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].Number > items[j].Number
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

// SaveFile writes a relative file inside an item's directory atomically, preventing path traversal.
func SaveFile(itemDir, relPath string, data []byte) error {
	cleanRel := filepath.Clean(relPath)
	if filepath.IsAbs(cleanRel) || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("invalid relative path %q", relPath)
	}
	target := filepath.Join(itemDir, cleanRel)
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	return writeAtomic(target, data)
}

// LoadDiff reads pr.diff (or a specific commit/compare patch) from an archived PR directory.
func LoadDiff(root, owner, repo string, number int, relPath string) (string, error) {
	path := filepath.Join(ItemDir(root, owner, repo, KindPR, number), relPath)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// DeleteItem removes a single archived PR or issue directory.
func DeleteItem(root, owner, repo string, kind ItemKind, number int) error {
	if owner == "" || repo == "" || number <= 0 {
		return fmt.Errorf("invalid delete target %s/%s#%d", owner, repo, number)
	}
	dir := ItemDir(root, owner, repo, kind, number)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("archived %s %s/%s#%d not found", kind, owner, repo, number)
	}
	return os.RemoveAll(dir)
}

// DeleteRepo removes all archived PRs and issues for a specific owner/repo.
func DeleteRepo(root, owner, repo string) error {
	if owner == "" || repo == "" {
		return fmt.Errorf("invalid repo %s/%s", owner, repo)
	}
	dir := filepath.Join(root, owner, repo)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no archives found for %s/%s", owner, repo)
	}
	return os.RemoveAll(dir)
}

// DeleteAll removes the entire archive root directory.
func DeleteAll(root string) error {
	if root == "" || root == "/" {
		return fmt.Errorf("refusing to delete invalid root %q", root)
	}
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return os.RemoveAll(root)
}

// writeAtomic writes to a temp file in the same directory and renames it into place
// so an interrupted save never leaves behind a half-written JSON or diff file.
func writeAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, target)
}
