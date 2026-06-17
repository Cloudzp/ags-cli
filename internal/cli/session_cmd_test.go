package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TencentCloudAgentRuntime/ags-cli/internal/config"
	"github.com/TencentCloudAgentRuntime/ags-cli/internal/iostreams"
)

func TestSessionCommandTree(t *testing.T) {
	cmd := newSessionCommand()
	for _, name := range []string{"create", "get", "list", "delete", "update-title"} {
		if child, _, err := cmd.Find([]string{name}); err != nil || child == nil || child.Name() != name {
			t.Fatalf("session command missing %q: child=%v err=%v", name, child, err)
		}
	}
}

func TestSessionCreateUsesInternalEndpointAndSDKProtocol(t *testing.T) {
	var gotAction string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAction = r.Header.Get("X-TC-Action")
		if r.URL.Path != "/" {
			t.Fatalf("request path = %q, want /", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"req-1","Session":{"SessionId":"s-1","AppName":"demo","UserId":"alice","Title":"First","State":{"counter":1}}}}`))
	}))
	defer server.Close()

	resetSessionCommandState(t)
	t.Setenv("AGR_SESSION_ENDPOINT", server.URL)

	var out bytes.Buffer
	SetIOStreams(&iostreams.IOStreams{Out: &out, ErrOut: &bytes.Buffer{}})
	cmd := newSessionCommand()
	cmd.SetContext(t.Context())
	cmd.SetArgs([]string{
		"create",
		"--app-name", "demo",
		"--user-id", "alice",
		"--session-id", "s-1",
		"--title", "First",
		"--state", `{"counter":1}`,
	})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	if gotAction != "CreateSession" {
		t.Fatalf("X-TC-Action = %q, want CreateSession", gotAction)
	}
	if gotBody["AppName"] != "demo" || gotBody["UserId"] != "alice" || gotBody["SessionId"] != "s-1" {
		t.Fatalf("unexpected body: %#v", gotBody)
	}
	if gotBody["Title"] != "First" {
		t.Fatalf("Title = %#v", gotBody["Title"])
	}
	state, ok := gotBody["State"].(map[string]any)
	if !ok || state["counter"].(float64) != 1 {
		t.Fatalf("State = %#v", gotBody["State"])
	}
	if !bytes.Contains(out.Bytes(), []byte("s-1")) {
		t.Fatalf("output %q does not contain session id", out.String())
	}
}

func TestSessionCommandRequiresSessionEndpoint(t *testing.T) {
	resetSessionCommandState(t)
	cmd := newSessionCommand()
	cmd.SetArgs([]string{"create", "--app-name", "demo", "--user-id", "alice", "--session-id", "s-1"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected missing endpoint error")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("session endpoint")) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func resetSessionCommandState(t *testing.T) {
	t.Helper()
	config.SetConfigFile("")
	if err := config.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	outputFmt = ""
	jqExpr = ""
	generateSkeleton = false
	ios = &iostreams.IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
}
