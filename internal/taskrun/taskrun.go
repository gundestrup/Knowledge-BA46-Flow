// Package taskrun executes the LLM passes for the CLI and the HTTP server.
// It is the only place that builds Ollama clients for document work, so the
// rule for when content may reach a cloud or remote model exists once.
package taskrun

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"knowledge-ba46-flow/internal/analyzer"
	"knowledge-ba46-flow/internal/config"
	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/modelselection"
	"knowledge-ba46-flow/internal/ollama"
	"knowledge-ba46-flow/internal/websearch"
)

// Batch lists the passes of a run-everything job in execution order: metadata
// and vectors first, because the later passes use them as context.
var Batch = []string{
	config.TaskEnrich, config.TaskEmbed, config.TaskExpand, config.TaskFreshness, config.TaskAnalyze,
}

// Prepare validates the model choices and consent of a run before it starts, and
// returns the configuration to run it with. op is the job name.
func Prepare(ctx context.Context, c config.Config, op string, opts analyzer.RunOptions) (config.Config, error) {
	return modelselection.Prepare(ctx, c, op, modelselection.Options{
		Model: opts.Model, EmbedModel: opts.EmbedModel, External: opts.External,
		AllowCloud: opts.AllowCloud, AllowRemote: opts.AllowRemote, WebVerify: opts.WebVerify,
	})
}

// Model resolves the model one pass runs with. Embedding has its own override;
// a standalone embed run also accepts the general one.
func Model(c config.Config, task string, opts analyzer.RunOptions) (string, error) {
	if task == config.TaskEmbed {
		override := opts.EmbedModel
		if override == "" {
			override = opts.Model
		}
		return c.TaskModel(task, false, override)
	}
	return c.TaskModel(task, opts.External, opts.Model)
}

// BatchModel resolves the model one pass of a batch runs with. skip reports
// that the pass has no configured model and the batch continues without it,
// which a generation override rules out for every pass except embedding.
func BatchModel(c config.Config, task string, opts analyzer.RunOptions) (model string, skip bool, err error) {
	model, err = Model(c, task, batchOptions(task, opts))
	skip = errors.Is(err, config.ErrNoTaskModel) && (opts.Model == "" || task == config.TaskEmbed)
	return model, skip, err
}

// batchOptions keeps the generation override away from the embedding pass: a
// chat model cannot embed, and the two overrides are independent.
func batchOptions(task string, opts analyzer.RunOptions) analyzer.RunOptions {
	if task == config.TaskEmbed {
		opts.Model = ""
	}
	return opts
}

// Run executes one pass and returns its one-line summary.
func Run(ctx context.Context, c config.Config, db *database.DB, task string, opts analyzer.RunOptions) (string, error) {
	model, err := Model(c, task, opts)
	if err != nil {
		return "", err
	}
	client := clients{c: c, opts: opts}
	switch task {
	case config.TaskEnrich:
		// Enrichment is always a local-lane stage; it never runs as external.
		opts.EnrichOnly, opts.External, opts.Model = true, false, model
		r, err := analyzer.RunProgress(ctx, c, db, analyzer.Generators{Enrich: client.enrichment(model)}, opts)
		return r.Summary(model, model), err
	case config.TaskEmbed:
		r, err := analyzer.RunEmbed(ctx, c, db, analyzer.Generators{Embed: client.embedding(model)}, opts)
		return r.Summary(task, model), err
	case config.TaskAnalyze:
		return analyze(ctx, db, client, model)
	case config.TaskExpand, config.TaskFreshness:
		gens := analyzer.Generators{Analysis: client.generation(model)}
		if task == config.TaskFreshness && opts.WebVerify {
			gens.Search = websearch.New(c.OllamaAPIKey)
			gens.Verify = client.generation(c.VerifyModel(opts.External, opts.Model, model))
		}
		r, err := analyzer.RunTask(ctx, c, db, gens, task, opts)
		return r.Summary(task, model), err
	}
	return "", fmt.Errorf("unknown task %q", task)
}

// analyze runs full analysis with its optional enrichment and embedding stages.
func analyze(ctx context.Context, db *database.DB, client clients, model string) (string, error) {
	c, opts := client.c, client.opts
	fast, err := c.TaskModel(config.TaskEnrich, false, opts.Model)
	if err != nil {
		return "", err
	}
	gens := analyzer.Generators{Analysis: client.generation(model), Enrich: client.enrichment(fast)}
	embed, err := c.TaskModel(config.TaskEmbed, false, opts.EmbedModel)
	if err != nil && !errors.Is(err, config.ErrNoTaskModel) {
		return "", err
	}
	if embed != "" {
		gens.Embed = client.embedding(embed)
	}
	r, err := analyzer.RunProgress(ctx, c, db, gens, opts)
	return r.Summary(model, fast), err
}

// RunBatch executes every pass that has a model, in Batch order, and stops at
// the first failure. The summary covers the passes that finished, and names
// the one that failed.
func RunBatch(ctx context.Context, c config.Config, db *database.DB, opts analyzer.RunOptions) (string, error) {
	var parts []string
	for _, task := range Batch {
		_, skip, err := BatchModel(c, task, opts)
		if skip {
			continue
		}
		summary := ""
		if err == nil {
			summary, err = Run(ctx, c, db, task, batchOptions(task, opts))
		}
		if err != nil {
			return strings.Join(append(parts, task+" failed"), "; "), fmt.Errorf("%s: %w", task, err)
		}
		parts = append(parts, task+": "+summary)
	}
	return strings.Join(parts, "; "), nil
}

// clients builds the Ollama clients of one run. Each lane states which consent
// lets document content leave the machine; without it the model check refuses
// a cloud or remote model before any content is sent.
type clients struct {
	c    config.Config
	opts analyzer.RunOptions
}

// generation is the analysis lane: --external or --allow-remote.
func (k clients) generation(model string) *ollama.Client {
	return ollama.New(k.c.OllamaURL, model, k.c.RequestTimeoutSeconds, k.c.OllamaNumCtx, k.c.OllamaThink, k.c.OllamaKeepAlive).
		WithModelCheck(ollama.CapabilityCompletion, k.opts.External || k.opts.AllowRemote)
}

// enrichment is the fast metadata lane: --external, --allow-cloud or
// --allow-remote, with a shorter timeout and a capped reply.
func (k clients) enrichment(model string) *ollama.Client {
	return ollama.New(k.c.OllamaURL, model, int(k.c.EnrichmentTimeout().Seconds()), k.c.OllamaNumCtx, false, k.c.OllamaKeepAlive).
		WithOutputLimit(k.c.EnrichmentOutputTokens()).
		WithModelCheck(ollama.CapabilityCompletion, k.opts.External || k.opts.AllowCloud || k.opts.AllowRemote)
}

// embedding never follows --external: it needs --allow-cloud or --allow-remote.
func (k clients) embedding(model string) *ollama.Client {
	return ollama.New(k.c.OllamaURL, model, k.c.RequestTimeoutSeconds, 0, false, k.c.OllamaKeepAlive).
		WithModelCheck(ollama.CapabilityEmbedding, k.opts.AllowCloud || k.opts.AllowRemote)
}
