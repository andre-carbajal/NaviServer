package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	games "naviserver/internal/recipes"
)

func TestRecipeImportAndListingAreBoundedAndImmutable(t *testing.T) {
	handler, _ := pluginHandlerFixture(t)
	recipeV1Fixture, err := os.ReadFile(filepath.Join("..", "..", "recipes", "testdata", "minimal-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := games.NewStore(filepath.Join(t.TempDir(), "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	handler.Manager.Plugins.SetRecipeStore(store)

	importRecipe := func(body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.Recipes(recorder, httptest.NewRequest(http.MethodPost, "/recipes", strings.NewReader(body)))
		return recorder
	}
	if got := importRecipe(string(recipeV1Fixture)).Code; got != http.StatusCreated {
		t.Fatalf("valid recipe import returned %d", got)
	}
	if got := importRecipe(string(recipeV1Fixture)).Code; got != http.StatusCreated {
		t.Fatalf("idempotent import returned %d", got)
	}
	changed := strings.Replace(string(recipeV1Fixture), "Example Dedicated Server", "Changed Dedicated Server", 1)
	if got := importRecipe(changed).Code; got != http.StatusConflict {
		t.Fatalf("mutable same-version recipe returned %d", got)
	}
	if got := importRecipe(`{"unknown":true}`).Code; got != http.StatusBadRequest {
		t.Fatalf("invalid recipe returned %d", got)
	}
	if got := importRecipe(strings.Repeat("x", games.MaxDocument+1)).Code; got != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized recipe returned %d", got)
	}

	recorder := httptest.NewRecorder()
	handler.Recipes(recorder, httptest.NewRequest(http.MethodGet, "/recipes", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"id":"example.dedicated"`) || !strings.Contains(recorder.Body.String(), `"digest":`) {
		t.Fatalf("recipe catalog response %d: %s", recorder.Code, recorder.Body.String())
	}
	types := httptest.NewRecorder()
	handler.Types(types, httptest.NewRequest(http.MethodGet, "/server-types", nil))
	if types.Code != http.StatusOK || !strings.Contains(types.Body.String(), `"pluginId":"game-recipes"`) || !strings.Contains(types.Body.String(), `"recipe":`) {
		t.Fatalf("recipe type was not exposed with its revision pin: %d %s", types.Code, types.Body.String())
	}
	revisions, err := handler.Manager.Plugins.RecipeRevisions()
	if err != nil || len(revisions) != 1 {
		t.Fatalf("cannot resolve imported recipe fixture: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/recipes/example.dedicated/1.0.0/terms?digest="+revisions[0].Digest, nil)
	request.SetPathValue("id", revisions[0].Document.ID)
	request.SetPathValue("version", revisions[0].Document.Version)
	terms := httptest.NewRecorder()
	handler.RecipeTerms(terms, request)
	if terms.Code != http.StatusOK || !strings.Contains(terms.Body.String(), `"id":"example-terms"`) {
		t.Fatalf("pinned terms unavailable: %d %s", terms.Code, terms.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/recipes/example.dedicated/1.0.0/terms?digest=wrong", nil)
	request.SetPathValue("id", revisions[0].Document.ID)
	request.SetPathValue("version", revisions[0].Document.Version)
	terms = httptest.NewRecorder()
	handler.RecipeTerms(terms, request)
	if terms.Code != http.StatusNotFound {
		t.Fatalf("mismatched terms pin returned %d", terms.Code)
	}
}
