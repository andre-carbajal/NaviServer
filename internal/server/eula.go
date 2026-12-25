package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
)

const JavaEULAConsentID = "minecraft-eula"

var ErrJavaEULARequired = errors.New("Minecraft EULA is not accepted; open the authenticated server page to review and accept it before starting")

func IsJavaServer(srv *domain.Server) bool {
	return srv != nil && srv.RecipeID == "" && (srv.TypeID == "minecraft-java" || srv.PluginID == "minecraft-java" || srv.PluginID == "" && srv.Loader != "")
}

func (m *Manager) JavaEULAAccepted(serverID string) (bool, error) {
	srv, err := m.GetServer(serverID)
	if err != nil {
		return false, err
	}
	if srv == nil {
		return false, fmt.Errorf("server not found")
	}
	if !IsJavaServer(srv) {
		return true, nil
	}
	content, err := m.ReadFile(serverID, "eula.txt")
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return javaEULAValue(content), nil
}

func (m *Manager) AcceptJavaEULA(serverID, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return fmt.Errorf("authenticated user required")
	}
	srv, err := m.Store.GetServerByID(serverID)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}
	if !IsJavaServer(srv) {
		return fmt.Errorf("Minecraft Java EULA does not apply to this server")
	}
	if srv.Status != "STOPPED" {
		return fmt.Errorf("server must be stopped before accepting the Minecraft EULA")
	}
	previous, readErr := m.ReadFile(serverID, "eula.txt")
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	next := setJavaEULA(previous)
	if err = m.WriteFile(serverID, "eula.txt", next); err != nil {
		return err
	}

	var receipts []sdk.ConsentReceipt
	if len(srv.Consent) != 0 {
		if err = json.Unmarshal(srv.Consent, &receipts); err != nil {
			_ = restoreEULAFile(m, serverID, previous, readErr)
			return fmt.Errorf("invalid stored consent receipts: %w", err)
		}
	}
	receipt := sdk.ConsentReceipt{ID: JavaEULAConsentID, Version: "current", UserID: userID, AcceptedAt: time.Now().UTC().Format(time.RFC3339)}
	updated := false
	for i := range receipts {
		if receipts[i].ID == receipt.ID && receipts[i].Version == receipt.Version {
			receipts[i] = receipt
			updated = true
		}
	}
	if !updated {
		receipts = append(receipts, receipt)
	}
	encoded, err := json.Marshal(receipts)
	if err == nil {
		err = m.Store.UpdateServerConsent(serverID, encoded)
	}
	if err != nil {
		if rollbackErr := restoreEULAFile(m, serverID, previous, readErr); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("failed to restore eula.txt after consent persistence failure: %w", rollbackErr))
		}
		return err
	}
	return nil
}

func restoreEULAFile(m *Manager, serverID string, previous []byte, readErr error) error {
	if errors.Is(readErr, os.ErrNotExist) {
		return m.DeleteFile(serverID, "eula.txt")
	}
	return m.WriteFile(serverID, "eula.txt", previous)
}

func javaEULAValue(content []byte) bool {
	accepted := false
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "eula" {
			accepted = strings.EqualFold(strings.TrimSpace(value), "true")
		}
	}
	return accepted
}

func setJavaEULA(content []byte) []byte {
	lines := strings.Split(strings.TrimRight(string(content), "\r\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []byte("eula=true\n")
	}
	found := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "eula=") {
			lines[i] = "eula=true"
			found = true
		}
	}
	if !found {
		lines = append(lines, "eula=true")
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}
