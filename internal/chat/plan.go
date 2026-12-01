// Package chat compiles resolved Evoke declarations into an interactive
// chat session against a local LLM backend. It separates three concerns:
// compilation (Composition -> Plan), runtime lifecycle (the Backend, which
// Evoke either launches or connects to), and transport (the OpenAI-compatible
// Client).
//
// Evoke owns the backend: for each chat session it starts the backend named by
// the CHAT declaration as a child process, with the model and runtime settings
// resolved from the .evoke file, waits for it to become healthy, talks to it,
// and shuts it down when the session ends. It never leaves the process running,
// and it never attaches to one it did not start.
package chat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jesse0michael/evoke/internal/knowledge"
	evoke "github.com/jesse0michael/evoke/pkg/evoke"
)

// Role identifies the author of a chat message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is a single structured chat message. Evoke owns the transcript and
// resends it as needed; the backend request API is treated as stateless. The
// json tags are the stored-transcript format (see Memory); the wire format sent
// to a backend is wireMessage in client.go.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// TrustedConfig carries the machine-specific, trusted values that a portable
// .evoke file refers to by name. The caller assembles it from local settings
// and the environment before compilation; a shareable .evoke file names a model
// file (like an IMAGE checkpoint), and this says where such files live.
type TrustedConfig struct {
	// Executable is the backend binary (name on PATH or absolute path). It is
	// driver-specific; empty means the driver's default for the chosen backend.
	Executable string
	// ModelDirs are the directories searched for the model named in a CHAT
	// declaration — the "where my models live" for this machine, analogous to
	// ComfyUI's models directory for checkpoints. Also searched for knowledge
	// database files referenced by KNOWLEDGE declarations.
	ModelDirs []string
	// EmbedURL is the ollama-compatible API base URL for query-time embeddings
	// (default: http://localhost:11434).
	EmbedURL string
	// Host and Port are the loopback endpoint the server binds to.
	Host string
	Port int
}

// RuntimeSpec is everything needed to launch the backend process.
type RuntimeSpec struct {
	Executable    string
	Host          string
	Port          int
	ContextWindow int
	GPULayers     int
	// PromptCacheBytes caps the backend's in-memory prompt cache. 0 leaves the
	// runtime's default, which for mlx_lm.server is unbounded.
	PromptCacheBytes int64
}

// Sampling holds per-response generation settings. Optional values are nil when
// the declaration does not set them, so the backend applies its own default.
type Sampling struct {
	Temperature     *float64
	TopP            *float64
	MaxOutputTokens int
	RepeatPenalty   *float64
	Seed            *int
	Stop            []string
	// Thinking toggles a reasoning model's chain of thought. nil leaves the
	// backend's own default in place. It travels per request rather than on the
	// launch command, so it stays a property of the character.
	Thinking *bool
}

// HistoryPolicy configures the deterministic sliding-window context budget.
type HistoryPolicy struct {
	ContextWindow  int
	SafetyMargin   int
	MinRecentTurns int
}

// InputBudget is the maximum number of tokens available for the request input,
// after reserving room for the response and a safety margin.
func (h HistoryPolicy) InputBudget(maxOutputTokens int) int {
	return h.ContextWindow - maxOutputTokens - h.SafetyMargin
}

// Plan is the validated, immutable chat execution plan produced by Compile.
// By the time it exists, everything needed by the runtime is fixed; the live
// loop never re-parses or re-merges declarations.
type Plan struct {
	Backend      string
	Runtime      RuntimeSpec
	Model        string // logical model name (for display)
	ModelPath    string // resolved model reference, from trusted config
	SystemPrompt string
	Opening      string // scenario framing seeded once as the first turn ("" if none)
	Sampling     Sampling
	History      HistoryPolicy
	Knowledge    []knowledge.Config // RAG knowledge bases from KNOWLEDGE declarations
	// Stream shows a reply as it generates. nil leaves the choice to local
	// settings and the command line.
	Stream  *bool
	Display Display
	// Picture is what the character's files say the renderer draws: where the
	// /image and /comic storyboards start from.
	Picture     Picture
	Sources     []string
	Diagnostics []string
}

// Display holds human-facing metadata for the interactive session.
type Display struct {
	CharacterName string
	Backend       string
	Model         string
	ContextWindow int
}

const (
	defaultContextWindow   = 8192
	defaultMaxOutputTokens = 512
	defaultSafetyMargin    = 256
	defaultMinRecentTurns  = 1
	defaultGPULayers       = 99
	defaultHost            = "127.0.0.1"
	defaultPort            = 8080
)

// Compile turns a resolved Composition and trusted local configuration into a
// validated Plan. It performs all validation that can happen before launching
// a backend, returning a joined error describing every problem found. It does
// not touch the filesystem or the network — path/binary existence is checked at
// launch time, keeping compilation pure and independently testable.
func Compile(comp *evoke.Composition, trusted TrustedConfig) (*Plan, error) {
	if comp == nil || comp.Chat == nil {
		return nil, errors.New("no effective CHAT declaration in the resolved composition")
	}

	s := settings(comp.Chat.Settings)
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	plan := &Plan{
		Sources: comp.Sources,
	}

	// Backend driver. The driver fixes the launch command and how a model
	// reference is resolved; everything else is shared across runtimes.
	plan.Backend = strings.ToLower(cmpOr(s.str("backend"), backendLlamaCpp))
	drv, known := driverFor(plan.Backend)
	if !known {
		fail("unsupported chat backend %q (supported: %s)", plan.Backend, strings.Join(backendNames(), ", "))
		// Keep compiling against a known driver so the rest of the settings are
		// still checked and every problem is reported in one pass.
		drv = drivers[backendLlamaCpp]
	}

	// Model reference (required), resolved against the configured model
	// directories the way an IMAGE checkpoint is. What counts as a match is the
	// driver's call: a GGUF file for llama.cpp, a weights directory or a
	// Hugging Face repo id for MLX. A miss is a diagnostic here and a hard
	// error at launch, so compilation stays pure and succeeds on a machine
	// without the model present.
	model := s.str("model")
	if model == "" {
		fail("CHAT is missing a model reference")
	} else {
		plan.Model = model
		switch path, ok := drv.resolveModel(model, trusted.ModelDirs); {
		case ok:
			plan.ModelPath = path
		case len(trusted.ModelDirs) == 0:
			plan.Diagnostics = append(plan.Diagnostics,
				fmt.Sprintf("model %q cannot be resolved: no chat.model_paths configured in settings", model))
		default:
			plan.Diagnostics = append(plan.Diagnostics,
				fmt.Sprintf("model %q not found under chat.model_paths: %s", model, strings.Join(trusted.ModelDirs, ", ")))
		}
	}

	// Runtime / launch settings.
	plan.Runtime = RuntimeSpec{
		Executable:    cmpOr(trusted.Executable, drv.executable),
		Host:          cmpOr(trusted.Host, defaultHost),
		Port:          cmpOrInt(trusted.Port, defaultPort),
		ContextWindow: s.intDefault("context_window", defaultContextWindow, fail),
		GPULayers:     s.intDefault("gpu_layers", defaultGPULayers, fail),
	}
	if size := s.size("prompt_cache", fail); size != nil {
		plan.Runtime.PromptCacheBytes = *size
	}
	plan.Stream = s.boolean("stream", fail)

	// Settings the chosen runtime has no equivalent for are reported rather than
	// silently dropped, since one portable file may carry settings aimed at
	// several backends.
	for _, key := range drv.ignored {
		if s.has(key) {
			plan.Diagnostics = append(plan.Diagnostics,
				fmt.Sprintf("CHAT setting %q has no effect on the %s backend", key, plan.Backend))
		}
	}

	// Sampling.
	plan.Sampling = Sampling{
		Temperature:     s.float("temperature", fail),
		TopP:            s.float("top_p", fail),
		RepeatPenalty:   s.float("repeat_penalty", fail),
		Seed:            s.int("seed", fail),
		MaxOutputTokens: s.intDefault("max_output_tokens", defaultMaxOutputTokens, fail),
		Stop:            s.list("stop"),
		Thinking:        s.boolean("thinking", fail),
	}
	if plan.Sampling.MaxOutputTokens <= 0 {
		fail("max_output_tokens must be positive, got %d", plan.Sampling.MaxOutputTokens)
	}

	// History / context policy. The context window is shared: the backend is
	// launched with it and the budget is computed against it.
	plan.History = HistoryPolicy{
		ContextWindow:  plan.Runtime.ContextWindow,
		SafetyMargin:   s.intDefault("safety_margin", defaultSafetyMargin, fail),
		MinRecentTurns: s.intDefault("min_recent_turns", defaultMinRecentTurns, fail),
	}
	if plan.History.ContextWindow <= 0 {
		fail("context_window must be positive, got %d", plan.History.ContextWindow)
	}
	if plan.History.SafetyMargin < 0 {
		fail("safety_margin must not be negative, got %d", plan.History.SafetyMargin)
	}
	if plan.History.ContextWindow > 0 && plan.Sampling.MaxOutputTokens+plan.History.SafetyMargin >= plan.History.ContextWindow {
		fail("output reserve (%d) plus safety margin (%d) leaves no room in the context window (%d)",
			plan.Sampling.MaxOutputTokens, plan.History.SafetyMargin, plan.History.ContextWindow)
	}

	// Knowledge / RAG: resolve KNOWLEDGE declarations from the composition.
	for _, ks := range comp.Knowledge {
		// EmbedModel is deliberately left unset: the database records the model
		// its vectors were built with, and only an explicit embed_model= setting
		// should override that.
		cfg := knowledge.Config{
			EmbedURL: cmpOr(trusted.EmbedURL, knowledge.DefaultEmbedURL),
			TopK:     knowledge.DefaultTopK,
		}
		// The `db` setting names the file; resolve it via model_paths directories
		// the same way CHAT's `model` setting resolves a GGUF.
		dbName := ks.Settings["db"]
		if dbName == "" {
			fail("KNOWLEDGE %q is missing a db setting", ks.Argument)
		} else {
			switch path, ok := resolveGGUFPath(dbName, trusted.ModelDirs); {
			case ok:
				cfg.DBPath = path
			case len(trusted.ModelDirs) == 0:
				plan.Diagnostics = append(plan.Diagnostics,
					fmt.Sprintf("knowledge %q db %q cannot be resolved: no chat.model_paths configured in settings", ks.Argument, dbName))
			default:
				plan.Diagnostics = append(plan.Diagnostics,
					fmt.Sprintf("knowledge %q db file %q not found under chat.model_paths: %s", ks.Argument, dbName, strings.Join(trusted.ModelDirs, ", ")))
			}
		}
		if v, ok := ks.Settings["top_k"]; ok {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				cfg.TopK = n
			}
		}
		if v, ok := ks.Settings["embed_model"]; ok && v != "" {
			cfg.EmbedModel = v
		}
		plan.Knowledge = append(plan.Knowledge, cfg)
	}

	// System prompt is deterministic given the same composition + settings.
	plan.SystemPrompt = compileSystemPrompt(comp)
	if plan.SystemPrompt == "" {
		fail("compiled system prompt is empty; the character declarations carry no chat-relevant content")
	}

	// The scenario, if any, seeds the opening turn rather than the system prompt.
	plan.Opening = compileOpening(comp)

	plan.Display = Display{
		CharacterName: cmpOr(comp.Name, "assistant"),
		Backend:       plan.Backend,
		Model:         cmpOr(plan.Model, "(backend default)"),
		ContextWindow: plan.History.ContextWindow,
	}

	plan.Picture = Picture{
		Appearance: strings.Join(comp.Appearance.Positive, ", "),
		Look: Look{
			Apparel:     strings.Join(comp.Apparel.Positive, ", "),
			Environment: strings.Join(comp.Environment.Positive, ", "),
		},
	}

	plan.Diagnostics = append(plan.Diagnostics, s.unused()...)

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return plan, nil
}

// commandArgs returns the backend arguments (excluding the executable) for
// launching the backend process, delegating to the plan's driver.
func (p *Plan) commandArgs() []string {
	drv, ok := driverFor(p.Backend)
	if !ok {
		return nil
	}
	return drv.launchArgs(p)
}

// resolveGGUFPath resolves a single-file reference — a llama.cpp model or a
// KNOWLEDGE database — to an absolute path. It mirrors how a checkpoint
// filename is located in a models directory: an absolute path is used as-is;
// otherwise each configured directory is tried first as a direct (possibly
// nested) path, then searched recursively by file name. A ".gguf" extension is
// optional. It returns the first match.
func resolveGGUFPath(name string, dirs []string) (string, bool) {
	if name == "" {
		return "", false
	}
	if filepath.IsAbs(name) {
		return name, fileExists(name)
	}

	// Direct join: supports bare file names and explicit relative subpaths.
	candidates := []string{name}
	if filepath.Ext(name) == "" {
		candidates = append(candidates, name+".gguf")
	}
	for _, dir := range dirs {
		for _, c := range candidates {
			if p := filepath.Join(dir, c); fileExists(p) {
				return p, true
			}
		}
	}

	// Recursive search by base name, so a nested layout still resolves.
	wanted := map[string]bool{filepath.Base(name): true}
	if filepath.Ext(name) == "" {
		wanted[filepath.Base(name)+".gguf"] = true
	}
	for _, dir := range dirs {
		var found string
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // skip unreadable entries
			}
			if wanted[d.Name()] {
				found = path
				return fs.SkipAll
			}
			return nil
		})
		if found != "" {
			return found, true
		}
	}
	return "", false
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// cmpOr returns a if non-empty, otherwise b.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// cmpOrInt returns a if non-zero, otherwise b.
func cmpOrInt(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

// settingsReader is a small typed accessor over the resolved CHAT settings map
// that records which keys were consumed so unrecognized ones can be surfaced.
type settingsReader struct {
	m    map[string]string
	seen map[string]bool
}

func settings(m map[string]string) *settingsReader {
	if m == nil {
		m = map[string]string{}
	}
	return &settingsReader{m: m, seen: make(map[string]bool)}
}

// has reports whether the declaration set the key at all, so a setting the
// driver ignores can be distinguished from one that was never written.
func (r *settingsReader) has(key string) bool {
	_, ok := r.m[key]
	return ok
}

func (r *settingsReader) str(key string) string {
	r.seen[key] = true
	return strings.TrimSpace(r.m[key])
}

func (r *settingsReader) list(key string) []string {
	raw := r.str(key)
	if raw == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (r *settingsReader) float(key string, fail func(string, ...any)) *float64 {
	raw := r.str(key)
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		fail("invalid %s %q: must be a number", key, raw)
		return nil
	}
	return &v
}

// boolean reads an on/off setting. It accepts the words a .evoke author would
// reach for rather than Go's strconv set, since the format has no boolean type.
func (r *settingsReader) boolean(key string, fail func(string, ...any)) *bool {
	raw := strings.ToLower(r.str(key))
	if raw == "" {
		return nil
	}
	switch raw {
	case "on", "true", "yes", "enabled":
		v := true
		return &v
	case "off", "false", "no", "disabled":
		v := false
		return &v
	default:
		fail("invalid %s %q: must be on or off", key, raw)
		return nil
	}
}

func (r *settingsReader) int(key string, fail func(string, ...any)) *int {
	raw := r.str(key)
	if raw == "" {
		return nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		fail("invalid %s %q: must be an integer", key, raw)
		return nil
	}
	return &v
}

// byteUnits are decimal, matching the sizes mlx_lm.server itself accepts.
var byteUnits = map[string]int64{"": 1, "B": 1, "KB": 1e3, "K": 1e3, "MB": 1e6, "M": 1e6, "GB": 1e9, "G": 1e9}

// size reads a byte count written as a plain number or with a unit ("8GB",
// "512MB").
func (r *settingsReader) size(key string, fail func(string, ...any)) *int64 {
	raw := strings.ToUpper(strings.ReplaceAll(r.str(key), " ", ""))
	if raw == "" {
		return nil
	}
	split := strings.IndexFunc(raw, func(c rune) bool { return (c < '0' || c > '9') && c != '.' })
	if split < 0 {
		split = len(raw)
	}
	n, err := strconv.ParseFloat(raw[:split], 64)
	unit, known := byteUnits[raw[split:]]
	if err != nil || !known || n <= 0 {
		fail("invalid %s %q: must be a size such as 8GB or 512MB", key, r.m[key])
		return nil
	}
	v := int64(n * float64(unit))
	return &v
}

func (r *settingsReader) intDefault(key string, def int, fail func(string, ...any)) int {
	if v := r.int(key, fail); v != nil {
		return *v
	}
	return def
}

// unused returns diagnostics for CHAT settings keys that were never read.
func (r *settingsReader) unused() []string {
	var out []string
	for k := range r.m {
		if !r.seen[k] {
			out = append(out, fmt.Sprintf("ignored unknown CHAT setting %q", k))
		}
	}
	slices.Sort(out)
	return out
}
