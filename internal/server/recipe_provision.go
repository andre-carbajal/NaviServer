package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/google/uuid"
	"naviserver/internal/domain"
	"naviserver/internal/recipes"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (m *Manager) provisionRecipe(ctx context.Context, request ProvisionRequest) (*domain.Server, error) {
	if request.Recipe == nil || strings.TrimSpace(request.Name) == "" || request.InternalImportPath != "" || request.Version != "" {
		return nil, errors.New("recipe pin and name are required; recipe provisioning does not accept import paths or mutable versions")
	}
	revision, err := m.Plugins.ResolveRecipe(*request.Recipe)
	if err != nil || revision.Document.TypeID() != request.TypeID {
		return nil, errors.New("recipe revision does not match the selected server type")
	}
	host := recipes.HostPlatform()
	if !revision.Document.SupportsHost(host.OS, host.Arch, host.Distribution) {
		return nil, fmt.Errorf("recipe does not support this host platform")
	}
	if err := recipes.ValidateConsent(revision.Document.Terms, request.Consent, request.ActorID); err != nil {
		return nil, err
	}
	serverType, err := m.Plugins.ResolveType(recipes.ProviderID, request.TypeID, request.Recipe)
	if err != nil {
		return nil, err
	}
	configuration := sdk.ApplyDefaults(serverType.Configuration, request.Configuration)
	if err := sdk.ValidateConfiguration(serverType.Configuration, configuration); err != nil {
		return nil, err
	}
	configuration, endpoints, primaryPort, releasePorts, err := PortAllocatorFor(m.Store).Prepare(serverType, configuration, nil, "")
	if err != nil {
		return nil, fmt.Errorf("allocate recipe endpoints: %w", err)
	}
	defer releasePorts()
	if err := sdk.ValidateConfiguration(serverType.Configuration, configuration); err != nil {
		return nil, fmt.Errorf("allocated recipe configuration is invalid: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if request.OperationID == "" {
		request.OperationID = uuid.NewString()
	}
	if !validUUID(request.OperationID) {
		return nil, errors.New("invalid recipe operation ID")
	}
	if err := os.MkdirAll(m.ServersPath, 0755); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(m.ServersPath)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	id := uuid.NewString()
	folder := sanitizeFolderName(request.Name) + "-" + id[:8]
	directory := filepath.Join(root, folder)
	stage, err := os.MkdirTemp(root, ".recipe-stage-"+request.OperationID+"-")
	if err != nil {
		return nil, err
	}
	journalPath := ""
	directoryOwned, persisted := false, false
	defer func() {
		stageErr := os.RemoveAll(stage)
		if persisted {
			return
		}
		var directoryErr error
		if directoryOwned {
			directoryErr = os.RemoveAll(directory)
		}
		if stageErr == nil && directoryErr == nil && journalPath != "" {
			_ = os.Remove(journalPath)
		}
	}()
	payload := filepath.Join(stage, "payload")
	progress := func(percent float64) {
		if m.Jobs != nil && request.OperationID != "" {
			m.Jobs.Progress(sdk.Progress{OperationID: request.OperationID, Percent: percent})
		}
	}
	progress(5)
	fetcher := m.RecipeFetcher
	priorProgress := fetcher.Progress
	fetcher.Progress = func(downloaded, total int64) {
		if priorProgress != nil {
			priorProgress(downloaded, total)
		}
		if total > 0 {
			ratio := float64(downloaded) / float64(total)
			if ratio > 1 {
				ratio = 1
			}
			progress(10 + 60*ratio)
		} else {
			progress(35)
		}
	}
	archive, err := fetcher.Fetch(ctx, revision.Document.Artifact)
	if err != nil {
		return nil, err
	}
	progress(75)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := recipes.ExtractArchive(archive, revision.Document.Artifact.Format, payload); err != nil {
		return nil, err
	}
	progress(90)
	if err := recipes.WriteFiles(payload, revision.Document.Files, configuration); err != nil {
		return nil, err
	}
	progress(95)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(directory); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("server destination already exists")
	}
	journalPath, err = writeRecipeProvisionJournal(root, recipeProvisionJournal{
		OperationID: request.OperationID, ServerID: id, StageName: filepath.Base(stage), FolderName: folder,
		Recipe: revision.Ref(), CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	if err := os.Rename(payload, directory); err != nil {
		return nil, err
	}
	directoryOwned = true
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rawConfiguration, err := json.Marshal(configuration)
	if err != nil {
		return nil, err
	}
	consent, err := json.Marshal(request.Consent)
	if err != nil {
		return nil, err
	}
	serverRecord := &domain.Server{
		Consent: consent, ID: id, Name: strings.TrimSpace(request.Name), FolderName: folder,
		PluginID: recipes.ProviderID, TypeID: request.TypeID, RecipeID: revision.Document.ID,
		RecipeVersion: revision.Document.Version, RecipeDigest: revision.Digest,
		Configuration: rawConfiguration, Version: revision.Document.Version, Status: "STOPPED",
		CreatedAt: time.Now(), Capabilities: &serverType.Capabilities, PluginAvailable: true,
		Endpoints: endpoints, Port: primaryPort,
	}
	serverRecord.RAM = configInt(configuration, "ram")
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.Store.SaveServer(serverRecord); err != nil {
		return nil, err
	}
	persisted = true
	_ = os.Remove(journalPath)
	return serverRecord, nil
}
