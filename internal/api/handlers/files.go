package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"naviserver/internal/domain"
)

func writeFileError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

const maxEditableFileBytes int64 = 16 << 20

type FilesHandler struct {
	*BaseHandler
}

func (h *FilesHandler) HandleListFiles(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path := r.URL.Query().Get("path")
	if path == "" {
		path = "/"
	}

	if !h.hasPermission(r, id, domain.PermFilesRead) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	files, err := h.Manager.ListFiles(id, path)
	if err != nil {
		writeFileError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(files)
}

func (h *FilesHandler) HandleGetFileContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path := r.URL.Query().Get("path")
	if path == "" {
		http.Error(w, "Missing path", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermFilesRead) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	content, err := h.Manager.ReadFile(id, path)
	if err != nil {
		writeFileError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.Write(content)
}

func (h *FilesHandler) HandleSaveFileContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path := r.URL.Query().Get("path")
	if path == "" {
		http.Error(w, "Missing path", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermFilesWrite) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxEditableFileBytes)
	content, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "File too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Failed to read body", http.StatusInternalServerError)
		return
	}

	if err := h.Manager.WriteFile(id, path, content); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "file.write", "file", path, id, map[string]any{"path": path})

	w.WriteHeader(http.StatusOK)
}

func (h *FilesHandler) HandleCreateDirectory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermFilesWrite) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err := h.Manager.CreateDirectory(id, req.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "file.write", "directory", req.Path, id, map[string]any{"path": req.Path})

	w.WriteHeader(http.StatusOK)
}

func (h *FilesHandler) HandleDeleteFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path := r.URL.Query().Get("path")
	if path == "" {
		http.Error(w, "Missing path", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermFilesWrite) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err := h.Manager.DeleteFile(id, path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "file.delete", "file", path, id, map[string]any{"path": path})

	w.WriteHeader(http.StatusNoContent)
}

func (h *FilesHandler) HandleDownloadFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path := r.URL.Query().Get("path")
	if path == "" {
		http.Error(w, "Missing path", http.StatusBadRequest)
		return
	}
	archive := r.URL.Query().Get("archive")
	if archive != "" && archive != "true" {
		http.Error(w, "Invalid archive parameter", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermFilesRead) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	isDir := false
	entries, err := h.Manager.ListFiles(id, filepath.Dir(path))
	if err == nil {
		_, name := filepath.Split(path)
		for _, e := range entries {
			if e.Name == name && e.IsDirectory {
				isDir = true
				break
			}
		}
	}

	_, filename := filepath.Split(path)

	if isDir {
		w.Header().Set("Content-Disposition", attachmentContentDisposition(filename+".zip"))
		w.Header().Set(headerContentType, "application/zip")
		err := h.Manager.DownloadDirectory(id, path, w)
		if err != nil {
			// Too late for http.Error headers, but we can log it
			return
		}
		return
	}
	if archive == "true" {
		http.Error(w, "Only directories can be downloaded as archives", http.StatusBadRequest)
		return
	}

	fileReader, err := h.Manager.DownloadFile(id, path)
	if err != nil {
		writeFileError(w, err)
		return
	}
	defer fileReader.Close()

	w.Header().Set("Content-Disposition", attachmentContentDisposition(filename))
	w.Header().Set(headerContentType, "application/octet-stream")

	io.Copy(w, fileReader)
}

func (h *FilesHandler) HandleUploadFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dirPath := r.URL.Query().Get("path")
	if dirPath == "" {
		dirPath = "/"
	}

	if !h.hasPermission(r, id, domain.PermFilesWrite) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 100<<20)
	if err := r.ParseMultipartForm(100 << 20); err != nil {
		http.Error(w, "File too large", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Invalid file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	targetPath := filepath.Join(dirPath, header.Filename)
	relativePath := r.URL.Query().Get("relative_path")
	if relativePath != "" {
		targetPath = filepath.Join(dirPath, relativePath)
	}

	if err := h.Manager.UploadFile(id, targetPath, file); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "file.write", "file", targetPath, id, map[string]any{"path": targetPath, "upload": true})

	w.WriteHeader(http.StatusOK)
}
