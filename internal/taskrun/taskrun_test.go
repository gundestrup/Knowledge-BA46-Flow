package taskrun

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/analyzer"
	"knowledge-ba46-flow/internal/config"
	"knowledge-ba46-flow/internal/database"
)

// remoteModel serves a model that Ollama reports as running on another host
// and counts the requests that would carry document content.
func remoteModel(t *testing.T, capability string) (config.Config, *int) {
	t.Helper()
	contentRequests := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := map[string]any{"response": "{}", "done": true, "embeddings": [][]float32{{0.5}}}
		if r.URL.Path == "/api/show" {
			reply = map[string]any{
				"capabilities": []string{capability}, "remote_host": "https://example.invalid",
				"model_info": map[string]any{"m.context_length": 8192.0},
			}
		} else {
			*contentRequests++
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(srv.Close)
	return config.Config{OllamaURL: srv.URL, RequestTimeoutSeconds: 5, OllamaNumCtx: 2048}, contentRequests
}

// The consent rule per lane: which flag lets document content reach a remote
// model. Every other combination must be refused before content is sent.
func TestRemoteContentNeedsTheLanesOwnConsent(t *testing.T) {
	flags := map[string]analyzer.RunOptions{
		"none": {}, "external": {External: true}, "allow-cloud": {AllowCloud: true}, "allow-remote": {AllowRemote: true},
	}
	for _, lane := range []struct {
		name, capability, allowedBy string
		send                        func(clients) error
	}{
		{"generation", "completion", "external allow-remote", func(k clients) error {
			_, err := k.generation("m").Generate(t.Context(), "note", nil)
			return err
		}},
		{"enrichment", "completion", "external allow-cloud allow-remote", func(k clients) error {
			_, err := k.enrichment("m").Generate(t.Context(), "note", nil)
			return err
		}},
		{"embedding", "embedding", "allow-cloud allow-remote", func(k clients) error {
			_, err := k.embedding("m").Embed(t.Context(), "note")
			return err
		}},
	} {
		for flag, opts := range flags {
			c, sent := remoteModel(t, lane.capability)
			err := lane.send(clients{c: c, opts: opts})
			allowed := strings.Contains(" "+lane.allowedBy+" ", " "+flag+" ")
			if allowed != (err == nil) || allowed != (*sent == 1) {
				t.Errorf("%s with %s: allowed=%v, content requests=%d, err=%v", lane.name, flag, allowed, *sent, err)
			}
		}
	}
}

func TestModelKeepsEmbeddingOverrideSeparate(t *testing.T) {
	c := config.Config{
		OllamaModel: "gen", OllamaModelFast: "fast", OllamaModelExternal: "ext", OllamaEmbedModel: "emb",
		OllamaTaskModels: map[string][]string{config.TaskEmbed: {"emb", "emb-alt"}},
	}
	for _, test := range []struct {
		task string
		opts analyzer.RunOptions
		want string
	}{
		{config.TaskAnalyze, analyzer.RunOptions{}, "gen"},
		{config.TaskAnalyze, analyzer.RunOptions{External: true}, "ext"},
		{config.TaskEnrich, analyzer.RunOptions{External: true}, "fast"},
		{config.TaskEmbed, analyzer.RunOptions{External: true}, "emb"},
		{config.TaskEmbed, analyzer.RunOptions{Model: "emb-alt"}, "emb-alt"},
		{config.TaskEmbed, analyzer.RunOptions{Model: "gen", EmbedModel: "emb-alt"}, "emb-alt"},
	} {
		if got, err := Model(c, test.task, test.opts); err != nil || got != test.want {
			t.Errorf("Model(%s, %+v) = %q, %v; want %q", test.task, test.opts, got, err, test.want)
		}
	}
	// In a batch, a generation override must never reach the embedding pass.
	if got, skip, err := BatchModel(c, config.TaskEmbed, analyzer.RunOptions{Model: "gen"}); err != nil || skip || got != "emb" {
		t.Errorf("BatchModel(embed) = %q, %v, %v", got, skip, err)
	}
	c.OllamaEmbedModel, c.OllamaTaskModels = "", nil
	if _, skip, err := BatchModel(c, config.TaskEmbed, analyzer.RunOptions{Model: "gen"}); !skip || !errors.Is(err, config.ErrNoTaskModel) {
		t.Errorf("unconfigured embedding: skip=%v err=%v", skip, err)
	}
}

func TestRunBatchNamesTheFailedPass(t *testing.T) {
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := config.Config{RepositoryPath: t.TempDir(), OllamaModel: "gen", PromptDirectory: filepath.Join(t.TempDir(), "missing")}
	summary, err := RunBatch(t.Context(), c, db, analyzer.RunOptions{Model: "unknown"})
	if err == nil || !strings.HasPrefix(err.Error(), "enrich: ") || summary != "enrich failed" {
		t.Fatalf("summary=%q err=%v", summary, err)
	}
	if _, err := Run(t.Context(), c, db, "verify", analyzer.RunOptions{}); err == nil {
		t.Fatal("verify is a sub-pass and must not run on its own")
	}
}
