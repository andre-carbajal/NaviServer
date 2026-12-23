package handlers

import (
	"encoding/json"
	"net/http"

	"naviserver/internal/recipes"
)

type RecipesHandler struct {
	*BaseHandler
}

type importEggRequest struct {
	Content string `json:"content"`
	Format  string `json:"format,omitempty"`
}

func (h *RecipesHandler) HandleImportEgg(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, recipes.MaxDocument*4)

	var req importEggRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON request body", http.StatusBadRequest)
		return
	}

	result, err := recipes.ConvertEgg(req.Content, req.Format)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}
