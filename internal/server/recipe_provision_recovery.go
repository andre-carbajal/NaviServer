package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"naviserver/internal/recipes"
)

const recipeOperationsDirectory = ".recipe-operations"

type recipeProvisionJournal struct {
	OperationID string      `json:"operationId"`
	ServerID    string      `json:"serverId"`
	StageName   string      `json:"stageName"`
	FolderName  string      `json:"folderName"`
	Recipe      recipes.Ref `json:"recipe"`
	CreatedAt   time.Time   `json:"createdAt"`
}

func writeRecipeProvisionJournal(root string, journal recipeProvisionJournal) (string, error) {
	if !validUUID(journal.OperationID) || !validUUID(journal.ServerID) || !strings.HasPrefix(journal.StageName, ".recipe-stage-"+journal.OperationID+"-") || filepath.Base(journal.StageName) != journal.StageName || filepath.Base(journal.FolderName) != journal.FolderName || !strings.HasSuffix(journal.FolderName, "-"+journal.ServerID[:8]) {
		return "", errors.New("invalid recipe provisioning journal identity")
	}
	directory := filepath.Join(root, recipeOperationsDirectory)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("invalid recipe operation journal directory")
	}
	path := filepath.Join(directory, journal.OperationID+".json")
	if _, err := os.Lstat(path); err == nil || !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("recipe operation journal already exists")
	}
	raw, err := json.Marshal(journal)
	if err != nil {
		return "", err
	}
	temporary, err := os.CreateTemp(directory, ".recipe-journal-*.tmp")
	if err != nil {
		return "", err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return "", err
	}
	return path, nil
}

func (m *Manager) RecoverRecipeProvisioning() error {
	if err := os.MkdirAll(m.ServersPath, 0755); err != nil {
		return err
	}
	root, err := filepath.Abs(m.ServersPath)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	journalDirectory := filepath.Join(root, recipeOperationsDirectory)
	entries, err := os.ReadDir(journalDirectory)
	if errors.Is(err, os.ErrNotExist) {
		return removeOrphanRecipeStages(root, nil)
	}
	if err != nil {
		return err
	}
	info, err := os.Lstat(journalDirectory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid recipe operation journal directory")
	}
	trackedStages := map[string]bool{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".recipe-journal-") && strings.HasSuffix(entry.Name(), ".tmp") && !entry.IsDir() {
			if err := os.Remove(filepath.Join(journalDirectory, entry.Name())); err != nil {
				return err
			}
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".json") || entry.IsDir() {
			return fmt.Errorf("unexpected recipe operation journal entry %q", entry.Name())
		}
		path := filepath.Join(journalDirectory, entry.Name())
		fileInfo, err := os.Lstat(path)
		if err != nil || !fileInfo.Mode().IsRegular() {
			return fmt.Errorf("invalid recipe operation journal file %q", entry.Name())
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		var journal recipeProvisionJournal
		if err := decoder.Decode(&journal); err != nil {
			return fmt.Errorf("invalid recipe operation journal: %w", err)
		}
		if err := ensureRecipeJournalEOF(decoder); err != nil {
			return err
		}
		if entry.Name() != journal.OperationID+".json" || !validUUID(journal.OperationID) || !validUUID(journal.ServerID) || filepath.Base(journal.StageName) != journal.StageName || !strings.HasPrefix(journal.StageName, ".recipe-stage-"+journal.OperationID+"-") || filepath.Base(journal.FolderName) != journal.FolderName || !validFolderName.MatchString(journal.FolderName) || !strings.HasSuffix(journal.FolderName, "-"+journal.ServerID[:8]) || journal.Recipe.ID == "" || journal.Recipe.Version == "" || journal.Recipe.Digest == "" {
			return errors.New("invalid recipe operation journal identity")
		}
		trackedStages[journal.StageName] = true
		record, err := m.Store.GetServerByID(journal.ServerID)
		if err != nil {
			return err
		}
		finalDirectory := filepath.Join(root, journal.FolderName)
		if record == nil {
			if err := os.RemoveAll(finalDirectory); err != nil {
				return err
			}
		} else {
			if record.PluginID != recipes.ProviderID || record.RecipeID != journal.Recipe.ID || record.RecipeVersion != journal.Recipe.Version || record.RecipeDigest != journal.Recipe.Digest || record.FolderName != journal.FolderName {
				return errors.New("recipe journal does not match persisted server; manual recovery required")
			}
			finalInfo, err := os.Lstat(finalDirectory)
			if err != nil || !finalInfo.IsDir() || finalInfo.Mode()&os.ModeSymlink != 0 {
				return errors.New("persisted recipe server directory is missing or unsafe")
			}
		}
		if err := os.RemoveAll(filepath.Join(root, journal.StageName)); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return removeOrphanRecipeStages(root, trackedStages)
}

func ensureRecipeJournalEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("trailing recipe operation journal data")
	}
	return nil
}

func removeOrphanRecipeStages(root string, tracked map[string]bool) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".recipe-stage-") || tracked[entry.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func validUUID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed.String() == value
}
