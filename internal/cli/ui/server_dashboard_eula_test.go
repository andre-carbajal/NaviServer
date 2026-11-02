package ui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"naviserver/pkg/sdk"
)

func TestAcceptEULAAndStartRequiresOrderedExplicitCalls(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/servers/java-one/eula":
			calls = append(calls, "accept")
			if r.Method != http.MethodPost || !strings.Contains(string(body), `"accepted":true`) {
				t.Errorf("unexpected EULA acceptance request: %s %s %s", r.Method, r.URL.Path, body)
			}
		case "/servers/java-one/start":
			calls = append(calls, "start")
			if r.Method != http.MethodPost {
				t.Errorf("unexpected start method: %s", r.Method)
			}
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	msg := acceptEULAAndStartCmd(sdk.NewClient(server.URL), "java-one")().(startServerMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	if strings.Join(calls, ",") != "accept,start" {
		t.Fatalf("expected acceptance before start, got %v", calls)
	}
}

func TestEULAConfirmationShowsTermsAndDecliningDoesNotSubmit(t *testing.T) {
	m := model{mode: ViewEULAConfirm, eulaServerID: "java-one", width: 80, height: 24}
	view := m.View()
	if !strings.Contains(view, "https://www.minecraft.net/en-us/eula") || !strings.Contains(view, "only if you agree") {
		t.Fatalf("EULA confirmation did not show terms and explicit choice: %s", view)
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	result := updated.(model)
	if result.mode != ViewDashboard || result.eulaServerID != "" || result.message != "EULA not accepted; server was not started" {
		t.Fatalf("declining EULA did not cancel the pending start: %+v", result)
	}
}
