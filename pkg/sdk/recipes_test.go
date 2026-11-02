package sdk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRecipeTermsAndProvisionUsePinnedAdminAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /recipes/example/1.0.0/terms":
			if r.URL.Query().Get("digest") != "abc" {
				t.Fatalf("terms request lost recipe digest: %s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":"terms","title":"Terms","url":"https://example.test/terms","version":"1"}]`))
		case "POST /plugin-servers":
			var body RecipeProvisionRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.RequestID != "request-1" || body.PluginID != "game-recipes" || body.TypeID != "recipe.example" || body.Recipe.Digest != "abc" || len(body.Consent) != 1 {
				t.Fatalf("recipe provision request lost its owner, pin or consent: %#v", body)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"operation","status":"running"}`))
		default:
			t.Errorf("unexpected recipe API request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL)
	ref := RecipeRef{ID: "example", Version: "1.0.0", Digest: "abc"}
	terms, err := client.GetRecipeTerms(ref)
	if err != nil || len(terms) != 1 || terms[0].ID != "terms" {
		t.Fatalf("terms request failed: %#v, %v", terms, err)
	}
	operation, err := client.CreateRecipeServer(RecipeProvisionRequest{
		RequestID: "request-1", Name: "Test", PluginID: "game-recipes", TypeID: "recipe.example", Recipe: ref,
		Configuration: map[string]any{"port": 1234}, Consent: []ConsentReceipt{{ID: terms[0].ID, Version: terms[0].Version}},
	})
	if err != nil || operation.ID != "operation" || operation.Status != "running" {
		t.Fatalf("recipe creation request failed: %#v, %v", operation, err)
	}
}
