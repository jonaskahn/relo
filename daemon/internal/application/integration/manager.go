// Package integration orchestrates coding-client setup, repair, rotation,
// and restore: the workflows that point an agent at this daemon.
package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The states one integration reports. off is an integration nothing was done
// to, on is one whose contribution still matches what Relo writes, drifted is
// one an update or an editor changed, and error is one whose last write failed.
const (
	StateOff     = "off"
	StateOn      = "on"
	StateDrifted = "drifted"
	StateError   = "error"
)

// The reasons one integration reports for needing the operator's attention.
const (
	ReasonModelsChanged = "models_changed"
	ReasonFileChanged   = "file_changed"
	ReasonFileMissing   = "file_missing"
)

// ReasonRestartCatalogNewer reports a managed client that started before Relo
// last wrote its model catalog, so it still holds the previous list.
const ReasonRestartCatalogNewer = "restart_catalog_newer"

// The kinds of file one integration owns.
const (
	KindKey         = "key"
	KindCodexConfig = "codex-config"
	KindCodexHelper = "codex-helper"
	// KindCodexLauncher is the record an earlier version kept for a wrapped
	// launcher. Nothing writes it now, and a stored one is never restored by
	// path because the path is the operator's own client.
	KindCodexLauncher  = "codex-launcher"
	KindClaudeSettings = "claude-settings"
	KindClaudeHelper   = "claude-helper"
	KindClaudeDesktop  = "claude-desktop"
)

// The ways one integration points its client at Relo. Env is the settings
// mode every integration was wired in before proxy mode existed: the client's
// own configuration names Relo's data plane. Proxy leaves the client talking
// to the vendor and puts Relo's intercept in the path instead.
const (
	ModeEnv   = "env"
	ModeProxy = "proxy"
)

// ErrUnknownMode reports a mode no integration understands.
var ErrUnknownMode = errors.New("unknown integration mode")

// NormalizeMode keeps the stored spelling one of the modes this build knows,
// and treats an absent one as the mode every earlier row was written in.
func NormalizeMode(mode string) (string, error) {
	switch strings.TrimSpace(mode) {
	case "", ModeEnv:
		return ModeEnv, nil
	case ModeProxy:
		return ModeProxy, nil
	default:
		return "", fmt.Errorf("%q: %w", mode, ErrUnknownMode)
	}
}

var (
	// ErrUnknownAgent reports an identifier no integration matches.
	ErrUnknownAgent = errors.New("unknown integration")
	// ErrSurfaceDisabled reports an agent whose protocol is served on no port,
	// so there is no address to point it at.
	ErrSurfaceDisabled = errors.New("the surface this agent speaks is not served")
	// ErrUnsupportedFile reports a plan item no writer handles.
	ErrUnsupportedFile = errors.New("relo does not write")
	// ErrRestoreBlocked reports a restore that could not read the copy it
	// would put back, which only a forced removal gets past.
	ErrRestoreBlocked = errors.New("the copy Relo snapshotted cannot be read")
)

var errForeignProviderReason = errors.New("the file already has a relo provider")

// foreignProvider reports a relo provider Relo did not write, in the same
// refusal shape the file port returns. It carries the same words, so a plan
// reads the same reason whether Relo or a file named it.
func foreignProvider() error {
	return NewFileRefusal(CodeForeignKey, errForeignProviderReason)
}

// Refusal codes a console translates. They travel with a preview that did not
// write anything.
const (
	CodeNotInstalled = "not_installed"
	CodeForeignKey   = "foreign_key"
	CodeRelativePath = "relative_path"
	CodeUnrecognised = "unrecognised"
)

// Record is one integration as it is stored.
type Record struct {
	ID           string
	Enabled      bool
	KeyID        string
	State        string
	LastError    string
	UpdatedAtMs  int64
	ModelsDigest string
	// Context1M is the Codex card's 1M button. A new row starts on.
	Context1M bool
	// Mode is how this integration points its client at Relo: ModeEnv or
	// ModeProxy. An empty value is ModeEnv, which is how every row written
	// before proxy mode existed reads.
	Mode string
}

// FileRecord is one file Relo wrote for an integration: where it is, the
// fingerprint of what Relo put there, and the copy of the operator's own
// file taken before the first write.
type FileRecord struct {
	IntegrationID string
	Kind          string
	Path          string
	Digest        string
	SnapshotPath  string
	UpdatedAtMs   int64
}

// OpRecord is one action Relo took, kept so the history of a machine's wiring
// is readable rather than inferred.
type OpRecord struct {
	ID            string
	IntegrationID string
	Action        string
	Detail        string
	CreatedAtMs   int64
}

// Store persists what one integration owns. The service implements it over the
// state database, so this package never opens one.
type Store interface {
	Integration(ctx context.Context, id string) (Record, bool, error)
	SaveIntegration(ctx context.Context, record Record) error
	Files(ctx context.Context, id string) ([]FileRecord, error)
	SaveFile(ctx context.Context, record FileRecord) error
	DeleteFiles(ctx context.Context, id string) error
	DeleteFile(ctx context.Context, id, kind string) error
	AppendOp(ctx context.Context, op OpRecord) error
}

// Options tune a manager.
type Options struct {
	Paths  PathResolver
	Agents AgentRegistry
	Files  ClientFiles
	Store  Store
	Logger *slog.Logger
	Now    func() time.Time
	// Models lists the catalog entries a managed client configuration names.
	// An empty list writes a provider with no models.
	Models func() []ModelRef
	// ClaudeModels lists what Claude Code's picker cache shows. When unset,
	// the cache uses Models.
	ClaudeModels func() []ModelRef
	// ClaudeAuth reports login or proxy. Nil detects it on this machine.
	ClaudeAuth func() ClaudeAuth
	// Proxy runs the intercept proxy mode points a client at. Nil means this
	// build offers no proxy mode.
	Proxy ProxyRuntime
	// Picker runs Claude Desktop's own model picker. Nil means this build
	// offers none.
	Picker DesktopPicker
}

// Manager owns every write an integration makes.
type Manager struct {
	paths        PathResolver
	agents       AgentRegistry
	files        ClientFiles
	store        Store
	logger       *slog.Logger
	now          func() time.Time
	models       func() []ModelRef
	claudeModels func() []ModelRef
	claudeAuth   func() ClaudeAuth
	proxy        ProxyRuntime
	picker       DesktopPicker
}

// New returns a manager over the given paths and store.
func New(options Options) *Manager {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Manager{
		paths: options.Paths, agents: options.Agents, files: options.Files,
		store: options.Store, logger: logger, now: now,
		models: options.Models, claudeModels: options.ClaudeModels, claudeAuth: options.ClaudeAuth,
		proxy: options.Proxy, picker: options.Picker,
	}
}

// FileView is one file an integration owns as a console reads it.
type FileView struct {
	Kind    string
	Path    string
	Present bool
	// Drifted is true when the file was edited after Relo wrote it and no
	// longer carries what Relo would write.
	Drifted bool
	// Outdated is true when nobody edited the file but this build would write
	// it differently, so Relo refreshes it without asking.
	Outdated bool
	Snapshot string
}

// Reason names why an integration needs the operator, with the concrete
// detail behind it: which file changed, or how the published model list moved.
// Added and Removed are zero when the client's file cannot be diffed.
type Reason struct {
	Code    string
	Path    string
	Added   int
	Removed int
}

// View is one integration as a console reads it. KeyHint and the token itself
// belong to the caller, which owns the client keys.
type View struct {
	Agent       Agent
	Enabled     bool
	State       string
	LastError   string
	Files       []FileView
	KeyID       string
	UpdatedAtMs int64
	// ModelsStale is true when the model list Relo would write now differs
	// from the one stored at setup, so the card can offer Repair without
	// changing the stored state.
	ModelsStale bool
	// Reasons name why an enabled integration needs the operator, in the
	// order the console lists them: files, then models.
	Reasons []Reason
	// Steps are what an operator does by hand for an agent Relo hands a key
	// to rather than configuring.
	Steps []string
	// Context1M is whether Codex setup writes the 1M window. It stays true
	// until the operator turns that button off.
	Context1M bool
	// Mode is how this integration points its client at Relo.
	Mode string
	// ProxyState is how the client's settings stand against proxy mode. It is
	// empty for an integration wired in settings mode.
	ProxyState ProxyModeState
}

// Agents lists every integration this build knows.
func (m *Manager) Agents() []Agent {
	return m.agents.Agents()
}

// PlannedFile is one file an enable would write, with the fragment it would
// put there. A refusal is reported the same way, so an operator reads what
// would happen before anything on the machine changes.
type PlannedFile struct {
	Kind     string
	Path     string
	Fragment string
	Refused  bool
	Reason   string
	// Code is the machine-readable reason a console translates. It is empty
	// when the plan can be written.
	Code string
}

// Preview reports what enabling one integration would write.
func (m *Manager) Preview(ctx context.Context, id string) ([]PlannedFile, error) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return nil, fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	planned := []PlannedFile{{Kind: KindKey, Path: m.paths.KeyFile(agent.ID)}}
	if agent.ManagesFiles {
		switch agent.ID {
		case "codex":
			planned = append(planned,
				PlannedFile{Kind: KindCodexHelper, Path: m.paths.HelperFile(agent.ID)},
				m.previewCodex(ctx, agent))
		case "claude-code":
			planned = append(planned,
				PlannedFile{Kind: KindClaudeHelper, Path: m.paths.HelperFile(agent.ID)},
				m.previewClaudeSettings(agent))
		case "claude-desktop":
			planned = append(planned, m.previewClaudeDesktop(agent))
		case ClientOpenCode, ClientHermes, ClientOpenClaw:
			planned = append(planned, m.previewManaged(ctx, agent))
		default:
			if m.agents.CatalogAgent(agent.ID) {
				planned = append(planned, m.previewCatalog(ctx, agent)...)
			}
		}
	}
	return planned, nil
}

// previewCodex reports what the Codex configuration would become.

func (m *Manager) previewCodex(ctx context.Context, agent Agent) PlannedFile {
	path := m.paths.CodexConfig()
	existing, err := m.files.ReadFileOrEmpty(path)
	if err != nil {
		return PlannedFile{Kind: KindCodexConfig, Path: path, Refused: true, Reason: err.Error()}
	}
	helperFile := m.paths.HelperFile(agent.ID)
	if _, err := m.files.MergeCodexConfig(existing, m.paths.BaseURL(agent.Protocol), m.files.CodexCatalogPath(path), helperFile, m.codexWideContext(ctx)); err != nil {
		return PlannedFile{Kind: KindCodexConfig, Path: path, Refused: true, Reason: err.Error()}
	}
	return PlannedFile{Kind: KindCodexConfig, Path: path, Fragment: m.files.CodexBlock(m.paths.BaseURL(agent.Protocol), helperFile)}
}

// previewClaudeSettings reports what the Claude Code settings would gain.

func (m *Manager) previewClaudeSettings(agent Agent) PlannedFile {
	path := m.paths.ClaudeSettings()
	existing, err := m.files.ReadFileOrEmpty(path)
	if err != nil {
		return PlannedFile{Kind: KindClaudeSettings, Path: path, Refused: true, Reason: err.Error()}
	}
	installHelper := m.claudeMode() != ClaudeAuthLogin
	if _, err := m.files.MergeClaudeSettings(existing, m.paths.BaseURL(agent.Protocol), m.paths.HelperFile(agent.ID), installHelper); err != nil {
		return PlannedFile{Kind: KindClaudeSettings, Path: path, Refused: true, Reason: err.Error()}
	}
	fragment := "env.ANTHROPIC_BASE_URL = " + m.paths.BaseURL(agent.Protocol) +
		"\nenv." + ClaudeGatewayDiscoveryEnv + " = 1"
	if installHelper {
		fragment += "\napiKeyHelper = " + m.paths.HelperFile(agent.ID)
	}
	return PlannedFile{Kind: KindClaudeSettings, Path: path, Fragment: fragment}
}

func (m *Manager) previewClaudeDesktop(agent Agent) PlannedFile {
	library := m.paths.DesktopLibrary()
	profile := m.files.DesktopProfilePath(library)
	if err := m.paths.DesktopInstalled(); err != nil {
		return refusedPlan(PlannedFile{Kind: KindClaudeDesktop, Path: profile}, err)
	}
	base := m.paths.BaseURL(agent.Protocol)
	return PlannedFile{
		Kind: KindClaudeDesktop, Path: profile,
		Fragment: "inferenceGatewayBaseUrl = " + base + "\nmodelDiscoveryEnabled = false",
	}
}

func (m *Manager) claudeMode() ClaudeAuth {
	if m.claudeAuth != nil {
		return m.claudeAuth()
	}
	return m.paths.ClaudeAuth()
}

func (m *Manager) previewManaged(ctx context.Context, agent Agent) PlannedFile {
	target, err := m.paths.ConfigTarget(agent.ID)
	plan := PlannedFile{Kind: target.Kind, Path: target.Path}
	if err != nil {
		return refusedPlan(plan, err)
	}
	fragment, err := m.files.Fragment(agent.ID, m.paths.BaseURL(agent.Protocol), m.modelList())
	if err != nil {
		return refusedPlan(plan, err)
	}
	plan.Fragment = fragment
	if err := m.files.Installed(target.Dir); err != nil {
		return refusedPlan(plan, err)
	}
	existing, err := m.files.ReadRegular(target.Path)
	if err != nil {
		return refusedPlan(plan, err)
	}
	present, err := m.files.HasReloProvider(agent.ID, existing)
	if err != nil {
		return refusedPlan(plan, err)
	}
	if present && !m.owns(ctx, agent.ID, target.Kind) {
		return refusedPlan(plan, foreignProvider())
	}
	return plan
}

func refusedPlan(plan PlannedFile, err error) PlannedFile {
	plan.Refused = true
	plan.Reason = err.Error()
	plan.Code = RefusalCode(err)
	return plan
}

func (m *Manager) modelList() []ModelRef {
	if m.models == nil {
		return nil
	}
	return m.models()
}

func (m *Manager) claudeModelList() []ModelRef {
	if m.claudeModels != nil {
		return m.claudeModels()
	}
	return m.modelList()
}

func (m *Manager) modelsFor(agent Agent) []ModelRef {
	switch agent.ID {
	case "claude-code", "claude-desktop":
		return m.claudeModelList()
	default:
		return m.modelList()
	}
}

// desktopProfileStale reports whether Claude Desktop's gateway profile has
// fallen behind the models Relo publishes. A proxy-mode Desktop keeps no
// profile, so there is nothing to fall behind.
func (m *Manager) desktopProfileStale(agent Agent, record Record, models []ModelRef) bool {
	if mode, _ := NormalizeMode(record.Mode); mode == ModeProxy {
		return false
	}
	// The rendered profile decides, because a behavior mapping can change
	// without the published roster changing.
	content, err := os.ReadFile(m.files.DesktopProfilePath(m.paths.DesktopLibrary()))
	if err != nil {
		// A missing profile is reported as its own reason, not as a model
		// change; rewriting it stays an explicit Repair.
		return false
	}
	return !m.files.DesktopProfileLists(string(content), m.paths.BaseURL(agent.Protocol), models)
}

func (m *Manager) modelsStale(agent Agent, record Record, files []FileRecord) bool {
	models := m.modelsFor(agent)
	switch agent.ID {
	case "codex":
		return !m.files.CodexCatalogLists(m.files.CodexCatalogPath(m.paths.CodexConfig()), models)
	case "claude-code":
		// Proxy mode keeps no gateway picker cache, on purpose: the picker is the
		// vendor's list with Relo's rows added on the wire, so there is no file
		// to fall behind the published models.
		if mode, _ := NormalizeMode(record.Mode); mode == ModeProxy {
			return false
		}
		return !m.files.GatewayCacheLists(m.paths.ClaudeConfigDir(), m.paths.BaseURL(agent.Protocol), models)
	case "claude-desktop":
		return m.desktopProfileStale(agent, record, models)
	}
	// The stored digest is only a hint for the other clients: a fingerprint
	// written by an older Relo can differ while the file on disk already
	// carries the models this build publishes. The file decides.
	if record.ModelsDigest == m.files.ModelsDigest(models) {
		return false
	}
	for _, file := range files {
		if file.Kind == KindKey || file.Kind == KindCodexLauncher {
			continue
		}
		content, err := os.ReadFile(file.Path)
		if err != nil || m.contributionDrifted(agent, file, string(content)) {
			return true
		}
	}
	return false
}

func (m *Manager) rememberModels(ctx context.Context, agent Agent) error {
	record, found, err := m.store.Integration(ctx, agent.ID)
	if err != nil || !found {
		return err
	}
	record.ModelsDigest = m.files.ModelsDigest(m.modelsFor(agent))
	record.UpdatedAtMs = m.now().UnixMilli()
	return m.store.SaveIntegration(ctx, record)
}

func (m *Manager) removeCodexCache(agent Agent) error {
	if agent.ID != "codex" {
		return nil
	}
	return m.files.StripReloFromCodexCache(filepath.Dir(m.paths.CodexConfig()))
}

func (m *Manager) owns(ctx context.Context, id, kind string) bool {
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return false
	}
	for _, file := range files {
		if file.Kind == kind {
			return true
		}
	}
	return false
}

// Inspect reports what one integration is right now: whether the files Relo
// wrote are still the ones in place, and which of them an editor or a client
// update replaced.
func (m *Manager) Inspect(ctx context.Context, id string) (View, error) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return View{}, fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	record, found, err := m.store.Integration(ctx, id)
	if err != nil {
		return View{}, err
	}
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return View{}, err
	}
	view := View{
		Agent: agent, Enabled: record.Enabled, State: stateOrOff(record.State),
		LastError: record.LastError, KeyID: record.KeyID, UpdatedAtMs: record.UpdatedAtMs,
		ModelsStale: record.Enabled && m.modelsStale(agent, record, files),
		Files:       []FileView{},
		Context1M:   agent.ID == "codex" && (!found || record.Context1M),
	}
	view.Mode, _ = NormalizeMode(record.Mode)
	if view.Mode == ModeProxy && found {
		view.ProxyState = m.ridingProxyState(ctx, agent, files)
	}
	view = m.inspectFiles(agent, files, view)
	if record.Enabled {
		view.Reasons = m.attentionReasons(agent, record, files, view.Files)
	}
	return view, nil
}

// attentionReasons names why an enabled integration needs the operator, with
// the concrete detail behind each: the file paths that changed, and how the
// model list moved.
func (m *Manager) attentionReasons(agent Agent, record Record, files []FileRecord, views []FileView) []Reason {
	reasons := fileReasons(views)
	if models := m.modelReason(agent, record, files); models != nil {
		reasons = append(reasons, *models)
	}
	return reasons
}

// modelReason names the model-list change when Relo now publishes a different
// set than the one the client's file carries.
func (m *Manager) modelReason(agent Agent, record Record, files []FileRecord) *Reason {
	if !m.modelsStale(agent, record, files) {
		return nil
	}
	diff := m.modelDiff(agent)
	return &Reason{Code: ReasonModelsChanged, Added: diff.Added, Removed: diff.Removed}
}

// modelDiff counts the published models missing from, or left over in, the
// client's own model file. A client with no diffable file reports none, so the
// sentence stays count-free.
func (m *Manager) modelDiff(agent Agent) ModelDiff {
	switch agent.ID {
	case "codex":
		models := m.modelsFor(agent)
		return m.files.CodexCatalogDiff(m.files.CodexCatalogPath(m.paths.CodexConfig()), models)
	case "claude-code":
		models := m.modelsFor(agent)
		return m.files.GatewayCacheDiff(m.paths.ClaudeConfigDir(), m.paths.BaseURL(agent.Protocol), models)
	}
	return ModelDiff{}
}

// fileReasons names every file Relo wrote that is now missing or was changed
// after Relo wrote it.
func fileReasons(files []FileView) []Reason {
	reasons := make([]Reason, 0, len(files))
	for _, file := range files {
		switch {
		case !file.Present:
			reasons = append(reasons, Reason{Code: ReasonFileMissing, Path: file.Path})
		case file.Drifted:
			reasons = append(reasons, Reason{Code: ReasonFileChanged, Path: file.Path})
		}
	}
	return reasons
}

func (m *Manager) inspectFiles(agent Agent, files []FileRecord, view View) View {
	for _, file := range files {
		if file.Kind == KindCodexLauncher {
			continue
		}
		entry := FileView{Kind: file.Kind, Path: file.Path, Snapshot: file.SnapshotPath}
		content, err := os.ReadFile(file.Path)
		switch {
		case err != nil:
			entry.Present = false
		default:
			entry.Present = true
			if m.contributionDrifted(agent, file, string(content)) {
				entry.Outdated = m.blockUntouched(agent, file, string(content))
				entry.Drifted = !entry.Outdated
			}
		}
		if entry.Drifted && view.State == StateOn {
			view.State = StateDrifted
		}
		view.Files = append(view.Files, entry)
	}
	return view
}

// RefreshOutdatedFiles rewrites the files Relo wrote that nobody edited but
// this build would write differently, such as after an upgrade. One edited or
// missing file leaves the whole agent alone, so Relo never rewrites a file
// beside one the operator changed. It publishes no env, mints no key, and
// never touches the client's process.
func (m *Manager) RefreshOutdatedFiles(ctx context.Context, id, token string) error {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	if !agent.ManagesFiles {
		return nil
	}
	view, err := m.Inspect(ctx, id)
	if err != nil || !view.Enabled {
		return err
	}
	if !refreshable(view.Files) {
		return nil
	}
	if agent.ID == "claude-desktop" {
		return m.refreshClaudeDesktopModels(ctx, agent)
	}
	mode, err := m.Mode(ctx, id)
	if err != nil {
		return err
	}
	// The stored mode is kept: a refresh that stated none would write the
	// settings file's keys over a client wired through the intercept.
	if err := m.provisionAgentFiles(ctx, agent, token, EnableOptions{Mode: mode}); err != nil {
		return err
	}
	if err := m.rememberModels(ctx, agent); err != nil {
		return err
	}
	m.appendOp(ctx, id, "refresh", "")
	return nil
}

// refreshable reports whether every file Relo wrote is still in place and at
// least one of them is what this build would write differently. One edited or
// missing file leaves the whole agent alone.
func refreshable(files []FileView) bool {
	outdated := false
	for _, file := range files {
		if file.Drifted || !file.Present {
			return false
		}
		outdated = outdated || file.Outdated
	}
	return outdated
}

// refreshClaudeDesktopModels adds behavior metadata to a profile Relo already
// manages without replacing it: the credential and unrelated settings stay,
// and the profile selection is not touched. Only the managed model rows and
// the gateway address are rewritten.
func (m *Manager) refreshClaudeDesktopModels(ctx context.Context, agent Agent) error {
	base := m.paths.BaseURL(agent.Protocol)
	content, err := m.files.UpdateDesktopModels(m.paths.DesktopLibrary(), base, m.claudeModelList())
	if err != nil || content == nil {
		return err
	}
	if err := m.rememberDesktopProfileDigest(ctx, agent.ID, content); err != nil {
		return err
	}
	if err := m.rememberModels(ctx, agent); err != nil {
		return err
	}
	m.appendOp(ctx, agent.ID, "refresh", "")
	return nil
}

// rememberDesktopProfileDigest records the bytes a model-only refresh wrote,
// so the next inspection sees Relo's own output rather than a drift.
func (m *Manager) rememberDesktopProfileDigest(ctx context.Context, id string, content []byte) error {
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Kind != KindClaudeDesktop {
			continue
		}
		file.Digest = m.files.Digest(string(content))
		file.UpdatedAtMs = m.now().UnixMilli()
		return m.store.SaveFile(ctx, file)
	}
	return nil
}

func (m *Manager) contributionDigest(id, kind, content string) string {
	if digest, ok := m.files.BlockDigest(kind, content, m.paths.HelperFile(id)); ok {
		return digest
	}
	return m.files.Digest(content)
}

func (m *Manager) blockUntouched(agent Agent, file FileRecord, content string) bool {
	if m.contributionDigest(agent.ID, file.Kind, content) == file.Digest {
		return true
	}
	// Records written before blocks were fingerprinted hold the whole file's
	// digest. They stay valid while the file is unedited; the next write
	// replaces them. Drop this once no supported upgrade starts below that build.
	return m.files.Digest(content) == file.Digest
}

func (m *Manager) contributionDrifted(agent Agent, file FileRecord, content string) bool {
	switch file.Kind {
	case KindCodexConfig:
		return !m.files.CodexConfigPointsAt(content, m.paths.BaseURL(agent.Protocol), m.paths.HelperFile(agent.ID))
	case KindClaudeSettings:
		return m.claudeSettingsDrifted(agent, content)
	case FileOpenCode, FileHermes, FileOpenClaw:
		return !m.files.ProviderPointsAt(agent.ID, content, m.paths.BaseURL(agent.Protocol), m.modelList())
	case KindClaudeDesktop:
		return !m.files.DesktopProfileLists(content, m.paths.BaseURL(agent.Protocol), m.claudeModelList())
	default:
		if m.files.CatalogKind(file.Kind) {
			return !m.files.KindPointsAt(file.Kind, content, m.paths.BaseURL(agent.Protocol), m.modelList())
		}
		return m.files.Digest(content) != file.Digest
	}
}

// EnableOptions carries per-setup choices beyond overwrite. OpenCodeVersions
// names which OpenCode generations setup writes: v1, v2, or v1+v2. It is
// ignored for every other agent, and empty keeps the generations already in
// the file, writing the current one when the file holds none.
type EnableOptions struct {
	Overwrite        bool
	OpenCodeVersions string
	// Mode is how the client is pointed at Relo. An empty value keeps the
	// mode the integration already carries, so callers that never mention a
	// mode keep writing the settings file they always did.
	Mode string
}

// Mode reports how one integration is wired, defaulting an absent value to
// the settings mode every earlier row was written in.
func (m *Manager) Mode(ctx context.Context, id string) (string, error) {
	record, found, err := m.store.Integration(ctx, id)
	if err != nil {
		return "", err
	}
	if !found {
		return ModeEnv, nil
	}
	mode, err := NormalizeMode(record.Mode)
	if err != nil {
		return ModeEnv, nil
	}
	return mode, nil
}

// EnableOverwriting writes everything one agent needs even when the client's
// file already holds something else: the key file its helper reads, the
// client's own configuration where Relo manages one, and the helper that
// starts the daemon on demand. The rest of that file is kept.
func (m *Manager) EnableOverwriting(ctx context.Context, id, token string) (View, error) {
	return m.EnableWith(ctx, id, token, EnableOptions{Overwrite: true})
}

// Enable wires one agent to Relo, refusing where the client's file already
// has a provider Relo does not own; EnableOverwriting takes it over instead.
func (m *Manager) Enable(ctx context.Context, id, token string) (View, error) {
	return m.EnableWith(ctx, id, token, EnableOptions{})
}

// EnableWith wires one agent the way Enable does, honouring the options it is
// given.
func (m *Manager) EnableWith(ctx context.Context, id, token string, opts EnableOptions) (View, error) {
	return m.enable(ctx, id, token, opts)
}

func (m *Manager) enable(ctx context.Context, id, token string, opts EnableOptions) (View, error) {
	agent, record, err := m.prepareEnable(ctx, id, &opts)
	if err != nil {
		return View{}, err
	}
	if err := m.writeEnableFiles(ctx, agent, token, opts); err != nil {
		return View{}, err
	}
	if err := m.recordEnable(ctx, agent, record, opts.Mode); err != nil {
		return View{}, err
	}
	m.appendOp(ctx, id, "enable", "")
	return m.Inspect(ctx, id)
}

// prepareEnable resolves the agent, the mode this setup runs in, and the
// record it writes through, leaving the mode on opts for the writers.
func (m *Manager) prepareEnable(ctx context.Context, id string, opts *EnableOptions) (Agent, Record, error) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return Agent{}, Record{}, fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	if err := m.requireSurface(agent); err != nil {
		return Agent{}, Record{}, err
	}
	mode, err := m.modeFor(ctx, agent, opts.Mode)
	if err != nil {
		return Agent{}, Record{}, err
	}
	opts.Mode = mode
	record, err := m.ensureRecord(ctx, agent.ID)
	if err != nil {
		return Agent{}, Record{}, err
	}
	return agent, record, nil
}

// writeEnableFiles writes everything one setup owns, in the order a client
// reads it: whatever the mode needs running, the key, the client's files, and
// the environment a launcher reads.
func (m *Manager) writeEnableFiles(ctx context.Context, agent Agent, token string, opts EnableOptions) error {
	if err := m.ensureModeReady(agent, opts.Mode); err != nil {
		return err
	}
	if err := m.writeKeyFile(ctx, agent, token); err != nil {
		return err
	}
	if err := m.provisionAgentFiles(ctx, agent, token, opts); err != nil {
		return err
	}
	return m.publishAgentEnv(ctx, agent)
}

// recordEnable stores what a successful setup achieved: the integration is
// on, in the mode this setup wrote, with the model list it was written from.
func (m *Manager) recordEnable(ctx context.Context, agent Agent, record Record, mode string) error {
	record.ID, record.Enabled, record.State, record.LastError = agent.ID, true, StateOn, ""
	record.Mode = mode
	record.ModelsDigest = m.files.ModelsDigest(m.modelsFor(agent))
	record.UpdatedAtMs = m.now().UnixMilli()
	return m.store.SaveIntegration(ctx, record)
}

// ensureModeReady starts whatever a mode needs before any file names it. The
// proxy's certificate and the address it binds must exist before the client is
// told to trust either, so a refusal here leaves the machine as it was.
func (m *Manager) ensureModeReady(agent Agent, mode string) error {
	if mode != ModeProxy {
		return nil
	}
	return m.ensureProxyMode(agent)
}

// modeFor resolves the mode an enable writes. An unstated mode keeps what the
// integration already carries, so a Repair never silently moves an operator
// off proxy mode and back onto the settings file.
func (m *Manager) modeFor(ctx context.Context, agent Agent, requested string) (string, error) {
	mode, err := NormalizeMode(requested)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(requested) != "" {
		if mode == ModeProxy && !supportsProxy(agent) {
			return "", fmt.Errorf("%s: proxy mode wires Claude Code and Claude Desktop only", agent.ID)
		}
		return mode, nil
	}
	existing, found, err := m.store.Integration(ctx, agent.ID)
	if err != nil || !found {
		return ModeEnv, nil
	}
	current, err := NormalizeMode(existing.Mode)
	if err != nil {
		return ModeEnv, nil
	}
	return current, nil
}

func (m *Manager) provisionAgentFiles(ctx context.Context, agent Agent, token string, opts EnableOptions) error {
	if err := m.retireLauncher(agent); err != nil {
		m.recordFailure(ctx, agent, err)
		return err
	}
	if agent.ManagesFiles {
		if err := m.writeClientFiles(ctx, agent, token, opts); err != nil {
			m.recordFailure(ctx, agent, err)
			return err
		}
	}
	return nil
}

func (m *Manager) stripContributions(agent Agent, files []FileRecord) error {
	for _, file := range files {
		if err := m.removeContribution(agent, file); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) retireAgentRemnants(ctx context.Context, agent Agent) error {
	if err := m.retireLauncher(agent); err != nil {
		return err
	}
	if err := m.store.DeleteFiles(ctx, agent.ID); err != nil {
		return err
	}
	if err := m.removeClaudeCache(agent); err != nil {
		return err
	}
	if err := m.removeDesktopProfile(agent); err != nil {
		return err
	}
	return m.removeCodexCache(agent)
}

func (m *Manager) publishAgentEnv(ctx context.Context, agent Agent) error {
	if err := m.files.PublishEnv(agent); err != nil {
		m.recordFailure(ctx, agent, err)
		return err
	}
	return nil
}

// agentToRetire resolves an integration that is about to be taken out, and
// refuses when another integration still depends on what it wires.
func (m *Manager) agentToRetire(ctx context.Context, id string) (Agent, error) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return Agent{}, fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	if err := m.retirePicker(ctx, agent); err != nil {
		return Agent{}, err
	}
	return agent, m.requireNoProxyDependents(ctx, agent)
}

// Disable removes everything Relo contributed and leaves the rest of the
// operator's files as they are. The snapshots stay on disk, so nothing Relo
// saw is lost by turning an integration off.
func (m *Manager) Disable(ctx context.Context, id string) (View, error) {
	agent, err := m.agentToRetire(ctx, id)
	if err != nil {
		return View{}, err
	}
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return View{}, err
	}
	if err := m.stripContributions(agent, files); err != nil {
		return View{}, err
	}
	if err := m.retireAgentRemnants(ctx, agent); err != nil {
		return View{}, err
	}
	if err := m.files.UnpublishEnv(agent); err != nil {
		return View{}, err
	}
	if err := m.recordDisable(ctx, id); err != nil {
		return View{}, err
	}
	m.appendOp(ctx, id, "disable", "")
	return m.Inspect(ctx, id)
}

func (m *Manager) recordDisable(ctx context.Context, id string) error {
	record, _, err := m.store.Integration(ctx, id)
	if err != nil {
		return err
	}
	record.ID, record.Enabled, record.State, record.LastError = id, false, StateOff, ""
	record.ModelsDigest = ""
	record.UpdatedAtMs = m.now().UnixMilli()
	return m.store.SaveIntegration(ctx, record)
}

// Rotate rewrites the files that carry the key, so a client that reads them
// picks the new one up on its next launch.
func (m *Manager) Rotate(ctx context.Context, id, token string) (View, error) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return View{}, fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	if _, err := m.ensureRecord(ctx, agent.ID); err != nil {
		return View{}, err
	}
	if err := m.writeKeyFile(ctx, agent, token); err != nil {
		return View{}, err
	}
	if agent.ID == "claude-code" {
		if err := m.writeKeyHelper(ctx, agent, KindClaudeHelper); err != nil {
			return View{}, err
		}
	}
	if agent.ID == "claude-desktop" {
		if mode, _ := m.Mode(ctx, id); mode != ModeProxy {
			if err := m.writeClaudeDesktop(ctx, agent, token); err != nil {
				return View{}, err
			}
		}
	}
	if err := m.files.PublishEnv(agent); err != nil {
		return View{}, err
	}
	if err := m.rememberModels(ctx, agent); err != nil {
		return View{}, err
	}
	m.appendOp(ctx, id, "rotate", "")
	return m.Inspect(ctx, id)
}

// Repair rewrites everything Relo contributed, which is what a client update
// that replaced a launcher or an editor that removed a block needs. A relo
// provider already in the file is taken over, so a repair never refuses the
// file it was asked to fix.
func (m *Manager) Repair(ctx context.Context, id, token string) (View, error) {
	view, err := m.EnableOverwriting(ctx, id, token)
	if err != nil {
		return View{}, err
	}
	m.appendOp(ctx, id, "repair", "")
	return view, nil
}

// Restore puts the operator's own files back exactly as they were before Relo
// first wrote them, and removes everything Relo contributed. A forced restore
// takes Relo's own contribution out of each file it cannot put back, which is
// what an operator who no longer holds the snapshot is left with.
func (m *Manager) Restore(ctx context.Context, id string, force bool) (View, error) {
	agent, err := m.agentToRetire(ctx, id)
	if err != nil {
		return View{}, err
	}
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return View{}, err
	}
	if err := m.retireLauncher(agent); err != nil {
		m.recordFailure(ctx, agent, err)
		return View{}, err
	}
	// Proxy mode's environment is Relo's own addition too, so it comes out
	// before the snapshots do: a snapshot taken before Relo ever wrote holds
	// no proxy keys, and restoring it would already leave the client clean.
	if err := m.retireClaudeProxySettings(agent); err != nil {
		m.recordFailure(ctx, agent, err)
		return View{}, err
	}
	kept, doomed, err := m.stripCatalogFiles(ctx, agent, files, force)
	if err != nil {
		return View{}, err
	}
	view, err := m.finishRestore(ctx, agent, kept, force)
	if err != nil {
		return View{}, err
	}
	if warnings := m.removeDoomed(doomed); len(warnings) != 0 {
		return m.recordRestoreWarning(ctx, agent.ID, warnings)
	}
	return view, nil
}

func (m *Manager) finishRestore(ctx context.Context, agent Agent, kept []FileRecord, force bool) (View, error) {
	// Every snapshot is read before anything is written, so a restore that
	// cannot complete leaves the operator's files as they were rather than
	// half rewritten. A failure keeps the stored file rows, which is what
	// makes the action worth retrying.
	staged, err := stageRestore(agent, kept, force)
	if err != nil {
		m.recordFailure(ctx, agent, err)
		return View{}, err
	}
	if err := m.applyStagedRestore(ctx, agent, staged, force); err != nil {
		return View{}, err
	}
	if err := m.clearRestoredState(ctx, agent, agent.ID); err != nil {
		return View{}, err
	}
	return m.recordRestore(ctx, agent.ID)
}

func (m *Manager) removeDoomed(doomed []FileRecord) []string {
	warnings := []string{}
	for _, file := range doomed {
		if err := os.Remove(file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			warnings = append(warnings, file.Path+": "+err.Error())
		}
	}
	return warnings
}

func (m *Manager) applyStagedRestore(ctx context.Context, agent Agent, staged []stagedRestore, force bool) error {
	for _, file := range staged {
		if err := m.applyRestore(file); err != nil {
			if force && file.action == stripRelo && RefusalCode(err) == CodeUnrecognised {
				if rerr := os.Remove(file.file.Path); rerr == nil || errors.Is(rerr, os.ErrNotExist) {
					continue
				}
			}
			m.recordFailure(ctx, agent, err)
			return err
		}
	}
	return nil
}

func (m *Manager) stripCatalogFiles(ctx context.Context, agent Agent, files []FileRecord, force bool) ([]FileRecord, []FileRecord, error) {
	// The snapshot of a catalog file stays a backup. Restore takes the relo
	// block out of the live file and does not put the snapshot back, so an
	// edit made after setup survives, and the file is not deleted.
	kept := make([]FileRecord, 0, len(files))
	doomed := make([]FileRecord, 0)
	for _, file := range files {
		if !m.files.CatalogKind(file.Kind) {
			kept = append(kept, file)
			continue
		}
		if err := m.stripCatalog(file); err != nil {
			if force {
				doomed = append(doomed, file)
				continue
			}
			blocked := err
			if RefusalCode(err) == CodeUnrecognised {
				blocked = fmt.Errorf("%w %s: %w", ErrRestoreBlocked, file.Path, err)
			}
			m.recordFailure(ctx, agent, blocked)
			return nil, nil, blocked
		}
	}
	return kept, doomed, nil
}

func (m *Manager) clearRestoredState(ctx context.Context, agent Agent, id string) error {
	if err := m.store.DeleteFiles(ctx, id); err != nil {
		return err
	}
	if err := m.removeClaudeCache(agent); err != nil {
		return err
	}
	if err := m.removeDesktopProfile(agent); err != nil {
		return err
	}
	if err := m.removeCodexCache(agent); err != nil {
		return err
	}
	if mode, err := m.Mode(ctx, id); err == nil && mode == ModeProxy && m.proxy != nil && id == ProxyOwner {
		// A removed integration must not leave a listener behind, nor the
		// certificate file the client was told to trust.
		if err := m.proxy.Retire(ProxyOwner); err != nil {
			return err
		}
	}
	return m.files.UnpublishEnv(agent)
}

func (m *Manager) recordRestore(ctx context.Context, id string) (View, error) {
	record, _, err := m.store.Integration(ctx, id)
	if err != nil {
		return View{}, err
	}
	record.ID, record.Enabled, record.State, record.LastError = id, false, StateOff, ""
	record.ModelsDigest = ""
	record.UpdatedAtMs = m.now().UnixMilli()
	if err := m.store.SaveIntegration(ctx, record); err != nil {
		return View{}, err
	}
	m.appendOp(ctx, id, "restore", "")
	return m.Inspect(ctx, id)
}

func (m *Manager) recordRestoreWarning(ctx context.Context, id string, warnings []string) (View, error) {
	record, _, err := m.store.Integration(ctx, id)
	if err != nil {
		return View{}, err
	}
	record.ID, record.Enabled, record.State = id, false, StateOff
	record.LastError = "removed with warnings: " + strings.Join(warnings, "; ")
	record.ModelsDigest = ""
	record.UpdatedAtMs = m.now().UnixMilli()
	if err := m.store.SaveIntegration(ctx, record); err != nil {
		return View{}, err
	}
	m.appendOp(ctx, id, "restore", strings.Join(warnings, "; "))
	return m.Inspect(ctx, id)
}

// writeKeyFile stores the raw client key where the agent's launcher and helper
// ensureRecord returns one integration's stored row, creating it when the

func (m *Manager) ensureRecord(ctx context.Context, id string) (Record, error) {
	record, found, err := m.store.Integration(ctx, id)
	if err != nil {
		return Record{}, err
	}
	if found {
		return record, nil
	}
	record = Record{ID: id, State: StateOff, UpdatedAtMs: m.now().UnixMilli(), Context1M: true}
	if err := m.store.SaveIntegration(ctx, record); err != nil {
		return Record{}, err
	}
	return record, nil
}

func (m *Manager) writeKeyFile(ctx context.Context, agent Agent, token string) error {
	path := m.paths.KeyFile(agent.ID)
	if err := m.files.WriteFileAtomic(path, []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	return m.store.SaveFile(ctx, FileRecord{
		IntegrationID: agent.ID, Kind: KindKey, Path: path,
		Digest: m.files.Digest(token + "\n"), UpdatedAtMs: m.now().UnixMilli(),
	})
}

func (m *Manager) writeClientFiles(ctx context.Context, agent Agent, token string, opts EnableOptions) error {
	switch agent.ID {
	case "codex":
		if err := m.writeKeyHelper(ctx, agent, KindCodexHelper); err != nil {
			return err
		}
		return m.writeCodexConfig(ctx, agent)
	case "claude-code":
		return m.writeClaudeClient(ctx, agent, opts)
	case "claude-desktop":
		return m.writeDesktopClient(ctx, agent, token, opts)
	case ClientOpenCode, ClientHermes, ClientOpenClaw:
		return m.writeManaged(ctx, agent, opts)
	default:
		if m.agents.CatalogAgent(agent.ID) {
			return m.writeCatalog(ctx, agent, opts.Overwrite)
		}
		return nil
	}
}

func (m *Manager) writeManaged(ctx context.Context, agent Agent, opts EnableOptions) error {
	target, err := m.paths.ConfigTarget(agent.ID)
	if err != nil {
		return err
	}
	if err := m.files.Installed(target.Dir); err != nil {
		return err
	}
	existing, err := m.files.ReadRegular(target.Path)
	if err != nil {
		return err
	}
	present, err := m.files.HasReloProvider(agent.ID, existing)
	if err != nil {
		return err
	}
	if present && !opts.Overwrite && !m.owns(ctx, agent.ID, target.Kind) {
		return foreignProvider()
	}
	merged, err := m.mergeManaged(agent, existing, opts)
	if err != nil {
		return err
	}
	return m.writeContribution(ctx, agent, fileContribution{kind: target.Kind, path: target.Path, content: merged, mode: 0o644})
}

func (m *Manager) mergeManaged(agent Agent, existing string, opts EnableOptions) (string, error) {
	if agent.ID != ClientOpenCode {
		return m.files.MergeProvider(agent.ID, existing, m.paths.BaseURL(agent.Protocol), m.modelList())
	}
	return m.files.MergeOpenCodeVersions(existing, m.paths.BaseURL(agent.Protocol), m.modelList(), m.openCodeVersions(existing, opts))
}

func (m *Manager) openCodeVersions(existing string, opts EnableOptions) string {
	if opts.OpenCodeVersions != "" {
		return opts.OpenCodeVersions
	}
	if present := m.files.OpenCodeVersionsPresent(existing); present != "" {
		return present
	}
	return "v2"
}

// OpenCodeVersions reports which generations hold Relo's provider in the
// OpenCode file: v1, v2, v1+v2, or empty when none does. A file Relo cannot
// read reads as none.
func (m *Manager) OpenCodeVersions(id string) string {
	agent, found := m.agents.AgentFor(id)
	if !found || agent.ID != ClientOpenCode {
		return ""
	}
	target, err := m.paths.ConfigTarget(agent.ID)
	if err != nil {
		return ""
	}
	existing, err := m.files.ReadRegular(target.Path)
	if err != nil {
		return ""
	}
	return m.files.OpenCodeVersionsPresent(existing)
}

// retireMovedTargets drops records for catalog files a client has since
// moved. An integration written before a file changed address keeps a record
// of the path it used then; the block Relo wrote there is left behind in a
// file nothing reads any more, so the record is retired instead of carried.
func (m *Manager) retireMovedTargets(ctx context.Context, id string, targets []ConfigTarget) {
	current := make(map[string]bool, len(targets))
	for _, target := range targets {
		current[target.Path] = true
	}
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return
	}
	for _, file := range files {
		if current[file.Path] {
			continue
		}
		if err := m.stripCatalog(file); err != nil {
			if RefusalCode(err) == CodeUnrecognised {
				if derr := m.store.DeleteFile(ctx, id, file.Kind); derr != nil {
					m.recordFailure(ctx, Agent{ID: id}, derr)
					return
				}
				continue
			}
			m.recordFailure(ctx, Agent{ID: id}, err)
			return
		}
		if err := m.store.DeleteFile(ctx, id, file.Kind); err != nil {
			m.recordFailure(ctx, Agent{ID: id}, err)
			return
		}
	}
}

func (m *Manager) writeCatalog(ctx context.Context, agent Agent, overwrite bool) error {
	targets, err := m.paths.ConfigTargets(agent.ID)
	if err != nil {
		return err
	}
	m.retireMovedTargets(ctx, agent.ID, targets)
	for _, target := range targets {
		if err := os.MkdirAll(target.Dir, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", target.Dir, err)
		}
		existing, err := m.files.ReadRegular(target.Path)
		if err != nil {
			return err
		}
		present, err := m.files.KindHasRelo(target.Kind, existing)
		if err != nil {
			return err
		}
		if present && !overwrite && !m.owns(ctx, agent.ID, target.Kind) {
			return foreignProvider()
		}
		merged, err := m.files.MergeKind(target.Kind, existing, m.paths.BaseURL(agent.Protocol), m.modelList())
		if err != nil {
			return err
		}
		if err := m.writeContribution(ctx, agent, fileContribution{kind: target.Kind, path: target.Path, content: merged, mode: 0o644}); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) previewCatalog(ctx context.Context, agent Agent) []PlannedFile {
	targets, err := m.paths.ConfigTargets(agent.ID)
	if err != nil {
		return []PlannedFile{refusedPlan(PlannedFile{Kind: KindKey, Path: m.paths.KeyFile(agent.ID)}, err)}
	}
	planned := make([]PlannedFile, 0, len(targets))
	for _, target := range targets {
		planned = append(planned, m.previewCatalogTarget(ctx, agent, target))
	}
	return planned
}

func (m *Manager) previewCatalogTarget(ctx context.Context, agent Agent, target ConfigTarget) PlannedFile {
	fragment, ferr := m.files.MergeKind(target.Kind, "", m.paths.BaseURL(agent.Protocol), m.modelList())
	plan := PlannedFile{Kind: target.Kind, Path: target.Path, Fragment: fragment}
	if ferr != nil {
		return refusedPlan(plan, ferr)
	}
	existing, rerr := m.files.ReadRegular(target.Path)
	if rerr != nil {
		return refusedPlan(plan, rerr)
	}
	present, herr := m.files.KindHasRelo(target.Kind, existing)
	if herr != nil {
		return refusedPlan(plan, herr)
	}
	if present && !m.owns(ctx, agent.ID, target.Kind) {
		return refusedPlan(plan, foreignProvider())
	}
	return plan
}

func (m *Manager) writeCodexConfig(ctx context.Context, agent Agent) error {
	path := m.paths.CodexConfig()
	existing, err := m.files.ReadFileOrEmpty(path)
	if err != nil {
		return err
	}
	catalogPath := m.files.CodexCatalogPath(path)
	models := m.modelList()
	if err := m.files.WriteCodexCatalog(catalogPath, models); err != nil {
		return err
	}
	if err := m.files.SyncCodexCache(filepath.Dir(catalogPath), models); err != nil {
		return err
	}
	merged, err := m.files.MergeCodexConfig(existing, m.paths.BaseURL(agent.Protocol), catalogPath, m.paths.HelperFile(agent.ID), m.codexWideContext(ctx))
	if err != nil {
		return err
	}
	return m.writeContribution(ctx, agent, fileContribution{kind: KindCodexConfig, path: path, content: merged, mode: 0o644})
}

func (m *Manager) codexWideContext(ctx context.Context) bool {
	record, found, err := m.store.Integration(ctx, "codex")
	if err != nil || !found {
		return true
	}
	return record.Context1M
}

// SetCodexContext stores the 1M button. A Codex integration that is already
// set up has its configuration rewritten so the window matches the button.
func (m *Manager) SetCodexContext(ctx context.Context, enabled bool) (View, error) {
	agent, found := m.agents.AgentFor("codex")
	if !found {
		return View{}, fmt.Errorf("codex: %w", ErrUnknownAgent)
	}
	record, err := m.ensureRecord(ctx, agent.ID)
	if err != nil {
		return View{}, err
	}
	record.Context1M = enabled
	record.UpdatedAtMs = m.now().UnixMilli()
	if err := m.store.SaveIntegration(ctx, record); err != nil {
		return View{}, err
	}
	if record.Enabled {
		if err := m.writeCodexConfig(ctx, agent); err != nil {
			return View{}, err
		}
	}
	m.appendOp(ctx, agent.ID, "context", "")
	return m.Inspect(ctx, agent.ID)
}

// writeClaudeClient writes the Claude Code wiring for the mode this setup
// runs in: the settings that name Relo's surface, or the environment that
// reaches the vendor through Relo's intercept.
func (m *Manager) writeClaudeClient(ctx context.Context, agent Agent, opts EnableOptions) error {
	if opts.Mode == ModeProxy {
		if err := m.retireClaudeHelper(agent); err != nil {
			return err
		}
		return m.writeClaudeProxySettings(ctx, agent)
	}
	return m.writeClaudeSettings(ctx, agent)
}

// retireClaudeHelper removes the key helper proxy mode does not use: a client
// talking to the vendor authenticates with its own login.
func (m *Manager) retireClaudeHelper(agent Agent) error {
	path := m.paths.HelperFile(agent.ID)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	if err := m.store.DeleteFile(context.Background(), agent.ID, KindClaudeHelper); err != nil {
		return err
	}
	return nil
}

func (m *Manager) writeClaudeSettings(ctx context.Context, agent Agent) error {
	if err := m.writeKeyHelper(ctx, agent, KindClaudeHelper); err != nil {
		return err
	}
	path := m.paths.ClaudeSettings()
	existing, err := m.files.ReadFileOrEmpty(path)
	if err != nil {
		return err
	}
	installHelper := m.claudeMode() != ClaudeAuthLogin
	merged, err := m.files.MergeClaudeSettings(existing, m.paths.BaseURL(agent.Protocol), m.paths.HelperFile(agent.ID), installHelper)
	if err != nil {
		return err
	}
	if err := m.writeContribution(ctx, agent, fileContribution{kind: KindClaudeSettings, path: path, content: merged, mode: 0o600}); err != nil {
		return err
	}
	return m.files.WriteGatewayCache(m.paths.ClaudeConfigDir(), m.paths.BaseURL(agent.Protocol), m.claudeModelList())
}

func (m *Manager) removeClaudeCache(agent Agent) error {
	if agent.ID != "claude-code" {
		return nil
	}
	return m.files.RemoveGatewayCache(m.paths.ClaudeConfigDir(), m.paths.BaseURL(agent.Protocol))
}

func (m *Manager) writeClaudeDesktop(ctx context.Context, agent Agent, token string) error {
	library := m.paths.DesktopLibrary()
	if err := m.paths.DesktopInstalled(); err != nil {
		return err
	}
	content, err := m.files.DesktopProfileContent(m.paths.BaseURL(agent.Protocol), token, m.claudeModelList())
	if err != nil {
		return err
	}
	path := m.files.DesktopProfilePath(library)
	if err := m.writeContribution(ctx, agent, fileContribution{kind: KindClaudeDesktop, path: path, content: string(content), mode: 0o600}); err != nil {
		return err
	}
	return m.files.SelectDesktopProfile(library)
}

// writeDesktopClient wires Claude Desktop for the mode this setup runs in: the
// gateway profile that makes it a third-party client, or nothing at all, because
// in proxy mode its processes read Claude Code's settings and the app keeps its
// own login. The two are exclusive on disk, so entering proxy mode takes the
// profile out and the previous selection back.
func (m *Manager) writeDesktopClient(ctx context.Context, agent Agent, token string, opts EnableOptions) error {
	if opts.Mode == ModeProxy {
		if err := m.removeDesktopProfile(agent); err != nil {
			return err
		}
		return m.store.DeleteFile(ctx, agent.ID, KindClaudeDesktop)
	}
	if token == "" {
		token = m.proxyKey(agent.ID)
	}
	return m.writeClaudeDesktop(ctx, agent, token)
}

func (m *Manager) removeDesktopProfile(agent Agent) error {
	if agent.ID != "claude-desktop" {
		return nil
	}
	return m.files.RemoveDesktopProfile(m.paths.DesktopLibrary())
}

func (m *Manager) writeKeyHelper(ctx context.Context, agent Agent, kind string) error {
	path := m.paths.HelperFile(agent.ID)
	script := m.files.KeyHelperScript(agent.ID)
	if err := m.files.WriteFileAtomic(path, []byte(script), 0o700); err != nil {
		return err
	}
	return m.store.SaveFile(ctx, FileRecord{
		IntegrationID: agent.ID, Kind: kind, Path: path,
		Digest: m.files.Digest(script), UpdatedAtMs: m.now().UnixMilli(),
	})
}

func (m *Manager) retireLauncher(agent Agent) error {
	if agent.ID != "codex" {
		return nil
	}
	return m.files.RetireLauncher(m.paths.LauncherState(agent.ID))
}

type fileContribution struct {
	kind    string
	path    string
	content string
	mode    os.FileMode
}

func (m *Manager) writeContribution(ctx context.Context, agent Agent, contrib fileContribution) error {
	files, err := m.store.Files(ctx, agent.ID)
	if err != nil {
		return err
	}
	snapshotPath := ""
	for _, file := range files {
		if file.Kind == contrib.kind {
			snapshotPath = file.SnapshotPath
			break
		}
	}
	if snapshotPath == "" {
		created, err := m.files.Snapshot(contrib.path, m.paths.SnapshotDir(), agent.ID+"-"+contrib.kind)
		if err != nil {
			return err
		}
		snapshotPath = created
	}
	if existing, err := os.ReadFile(contrib.path); err != nil || string(existing) != contrib.content {
		if err := m.files.WriteFileAtomic(contrib.path, []byte(contrib.content), contrib.mode); err != nil {
			return err
		}
	}
	return m.store.SaveFile(ctx, FileRecord{
		IntegrationID: agent.ID, Kind: contrib.kind, Path: contrib.path,
		Digest: m.contributionDigest(agent.ID, contrib.kind, contrib.content), SnapshotPath: snapshotPath, UpdatedAtMs: m.now().UnixMilli(),
	})
}

func (m *Manager) removeManaged(agent Agent, file FileRecord) error {
	if file.SnapshotPath == "" {
		if err := os.Remove(file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", file.Path, err)
		}
		return nil
	}
	existing, err := m.files.ReadRegular(file.Path)
	if err != nil {
		return err
	}
	stripped, err := m.files.StripProvider(agent.ID, existing)
	if err != nil {
		return err
	}
	if strings.TrimSpace(stripped) == "" {
		if err := os.Remove(file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", file.Path, err)
		}
		return nil
	}
	return m.files.WriteFileAtomic(file.Path, []byte(stripped), 0o644)
}

func (m *Manager) removeContribution(agent Agent, file FileRecord) error {
	switch file.Kind {
	case KindCodexConfig:
		return m.removeCodexContribution(file)
	case KindClaudeSettings:
		return m.removeClaudeContribution(agent, file)
	case KindCodexLauncher:
		return nil
	case FileOpenCode, FileHermes, FileOpenClaw:
		return m.removeManaged(agent, file)
	default:
		return m.removeGenericContribution(agent, file)
	}
}

func (m *Manager) removeCodexContribution(file FileRecord) error {
	existing, err := m.files.ReadFileOrEmpty(file.Path)
	if err != nil {
		return err
	}
	stripped := m.files.StripCodexConfig(existing)
	if err := os.Remove(m.files.CodexCatalogPath(file.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if strings.TrimSpace(stripped) == "" {
		if err := os.Remove(file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", file.Path, err)
		}
		return nil
	}
	return m.files.WriteFileAtomic(file.Path, []byte(stripped), 0o644)
}

func (m *Manager) removeClaudeContribution(agent Agent, file FileRecord) error {
	existing, err := m.files.ReadFileOrEmpty(file.Path)
	if err != nil {
		return err
	}
	if strings.TrimSpace(existing) == "" {
		return nil
	}
	stripped, err := m.files.StripClaudeSettings(existing, m.paths.BaseURL(agent.Protocol), m.paths.HelperFile(agent.ID))
	if err != nil {
		return err
	}
	stripped, err = m.files.ClearReloClaudePreferences(stripped)
	if err != nil {
		return err
	}
	return m.files.WriteFileAtomic(file.Path, []byte(stripped), 0o600)
}

// ReadClaudePreferences reads the personal model choice from Claude Code's
// settings file.
func (m *Manager) ReadClaudePreferences() (ClaudePreferences, error) {
	content, err := m.files.ReadFileOrEmpty(m.paths.ClaudeSettings())
	if err != nil {
		return ClaudePreferences{}, err
	}
	return m.files.ReadClaudePreferences(content)
}

// WriteClaudePreferences stores one personal model choice and refreshes the
// fingerprint of the settings file Relo already tracks.
func (m *Manager) WriteClaudePreferences(ctx context.Context, update ClaudePreferenceUpdate) (ClaudePreferences, error) {
	path := m.paths.ClaudeSettings()
	content, err := m.files.ReadFileOrEmpty(path)
	if err != nil {
		return ClaudePreferences{}, err
	}
	updated, err := m.files.UpdateClaudePreferences(content, update)
	if err != nil {
		return ClaudePreferences{}, err
	}
	if err := m.files.WriteFileAtomic(path, []byte(updated), 0o600); err != nil {
		return ClaudePreferences{}, err
	}
	if err := m.rememberClaudeDigest(ctx, updated); err != nil {
		return ClaudePreferences{}, err
	}
	return m.files.ReadClaudePreferences(updated)
}

func (m *Manager) rememberClaudeDigest(ctx context.Context, content string) error {
	files, err := m.store.Files(ctx, "claude-code")
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Kind != KindClaudeSettings {
			continue
		}
		file.Digest = m.contributionDigest("claude-code", KindClaudeSettings, content)
		file.UpdatedAtMs = m.now().UnixMilli()
		return m.store.SaveFile(ctx, file)
	}
	return nil
}

func (m *Manager) removeGenericContribution(agent Agent, file FileRecord) error {
	if m.files.CatalogKind(file.Kind) {
		return m.stripCatalog(file)
	}
	if err := os.Remove(file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", file.Path, err)
	}
	return nil
}

func (m *Manager) stripCatalog(file FileRecord) error {
	if _, err := os.Lstat(file.Path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("read %s: %w", file.Path, err)
	}
	existing, err := m.files.ReadRegular(file.Path)
	if err != nil {
		return err
	}
	stripped, err := m.files.StripKind(file.Kind, existing)
	if err != nil {
		return err
	}
	if strings.TrimSpace(stripped) == "" {
		stripped = m.files.KeptDocument(file.Kind)
	}
	return m.files.WriteFileAtomic(file.Path, []byte(stripped), 0o644)
}

// ConfigApplied reports whether every file Relo wrote for this agent still
// carries what Relo writes now. Agents Relo writes nothing for are applied.
// The message names the file that is missing or different.
func (m *Manager) ConfigApplied(ctx context.Context, id string) (bool, string) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return false, id + ": unknown integration"
	}
	if !agent.ManagesFiles {
		return true, ""
	}
	files, err := m.store.Files(ctx, id)
	if err != nil {
		return false, err.Error()
	}
	for _, file := range files {
		if file.Kind == KindKey || file.Kind == KindCodexLauncher {
			continue
		}
		content, err := os.ReadFile(file.Path)
		if err != nil {
			return false, "the settings file is not in " + file.Path
		}
		if m.contributionDrifted(agent, file, string(content)) {
			return false, "the provider block is not in " + file.Path
		}
	}
	return true, ""
}

// VerifyContributions checks what setup wrote for one agent: the login
// environment still exports the key, every settings file is on disk, and
// every file still carries Relo's block. A missing settings file is written
// again from what setup would write now, and a missing env block is
// published again; both are reported as fixed. A file that is present but
// different is reported, never rewritten: that repair stays explicit.
func (m *Manager) VerifyContributions(ctx context.Context, id string) ([]VerifyCheck, error) {
	agent, found := m.agents.AgentFor(id)
	if !found {
		return nil, fmt.Errorf("%s: %w", id, ErrUnknownAgent)
	}
	checks := make([]VerifyCheck, 0, 3)
	if strings.TrimSpace(agent.EnvKey) != "" {
		checks = append(checks, m.verifyEnv(agent))
	}
	if !agent.ManagesFiles {
		return checks, nil
	}
	if failed, generated := m.ensureMissingFiles(ctx, agent); failed != "" {
		checks = append(checks, VerifyCheck{Name: CheckSettings, Detail: failed})
	} else {
		checks = append(checks, VerifyCheck{
			Name: CheckSettings, OK: true,
			Fixed:  len(generated) > 0,
			Detail: strings.Join(generated, ", "),
		})
	}
	applied, message := m.ConfigApplied(ctx, id)
	checks = append(checks, VerifyCheck{Name: CheckConfig, OK: applied, Detail: message})
	return checks, nil
}

func (m *Manager) verifyEnv(agent Agent) VerifyCheck {
	if m.files.EnvPublished(agent) {
		return VerifyCheck{Name: CheckEnv, OK: true}
	}
	if err := m.files.PublishEnv(agent); err != nil {
		return VerifyCheck{Name: CheckEnv, Detail: err.Error()}
	}
	if !m.files.EnvPublished(agent) {
		return VerifyCheck{Name: CheckEnv, Detail: "the login environment does not carry " + agent.EnvKey}
	}
	return VerifyCheck{Name: CheckEnv, OK: true, Fixed: true}
}

func (m *Manager) ensureMissingFiles(ctx context.Context, agent Agent) (string, []string) {
	files, err := m.store.Files(ctx, agent.ID)
	if err != nil {
		return err.Error(), nil
	}
	var failed string
	generated := []string{}
	for _, file := range files {
		if file.Kind == KindKey || file.Kind == KindCodexLauncher {
			continue
		}
		if _, err := os.Stat(file.Path); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			if failed == "" {
				failed = fmt.Errorf("read %s: %w", file.Path, err).Error()
			}
			continue
		}
		if err := m.regenerateMissing(ctx, agent, file); err != nil {
			if failed == "" {
				failed = err.Error()
			}
			continue
		}
		generated = append(generated, file.Path)
	}
	return failed, generated
}

func (m *Manager) regenerateMissing(ctx context.Context, agent Agent, file FileRecord) error {
	switch file.Kind {
	case KindCodexConfig:
		return m.writeCodexConfig(ctx, agent)
	case KindClaudeSettings:
		return m.writeClaudeSettings(ctx, agent)
	case KindClaudeDesktop:
		token, err := m.files.ReadFileOrEmpty(m.paths.KeyFile(agent.ID))
		if err != nil {
			return err
		}
		return m.writeClaudeDesktop(ctx, agent, strings.TrimSpace(token))
	case KindCodexHelper:
		return m.writeKeyHelper(ctx, agent, KindCodexHelper)
	case KindClaudeHelper:
		return m.writeKeyHelper(ctx, agent, KindClaudeHelper)
	case FileOpenCode, FileHermes, FileOpenClaw:
		return m.writeManaged(ctx, agent, EnableOptions{})
	default:
		if m.files.CatalogKind(file.Kind) {
			return m.writeCatalog(ctx, agent, false)
		}
		return fmt.Errorf("%w %s", ErrUnsupportedFile, file.Path)
	}
}

// What one staged restore does to one file: put the operator's own copy back,
// delete a file Relo created where the operator had none, or take Relo's
// contribution out of a file whose copy cannot be read.
const (
	restoreSnapshot = iota
	removeCreated
	stripRelo
)

type stagedRestore struct {
	agent   Agent
	file    FileRecord
	action  int
	content []byte
	mode    os.FileMode
}

func stageRestore(agent Agent, files []FileRecord, force bool) ([]stagedRestore, error) {
	staged := make([]stagedRestore, 0, len(files))
	for _, file := range files {
		if file.Kind == KindCodexLauncher {
			continue
		}
		if file.SnapshotPath == "" {
			staged = append(staged, stagedRestore{agent: agent, file: file, action: removeCreated})
			continue
		}
		content, err := os.ReadFile(file.SnapshotPath)
		if err != nil {
			if !force {
				return nil, fmt.Errorf("%w %s: %w", ErrRestoreBlocked, file.SnapshotPath, err)
			}
			staged = append(staged, stagedRestore{agent: agent, file: file, action: stripRelo})
			continue
		}
		mode := os.FileMode(0o600)
		if info, err := os.Stat(file.Path); err == nil {
			mode = info.Mode().Perm()
		}
		staged = append(staged, stagedRestore{
			agent: agent, file: file, action: restoreSnapshot, content: content, mode: mode,
		})
	}
	return staged, nil
}

func (m *Manager) applyRestore(file stagedRestore) error {
	switch file.action {
	case removeCreated:
		if err := os.Remove(file.file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", file.file.Path, err)
		}
		return nil
	case stripRelo:
		return m.removeContribution(file.agent, file.file)
	default:
		return m.files.WriteFileAtomic(file.file.Path, file.content, file.mode)
	}
}

func (m *Manager) requireSurface(agent Agent) error {
	if m.paths.BaseURL(agent.Protocol) == "" {
		return fmt.Errorf("%s: %w (%s)", agent.ID, ErrSurfaceDisabled, agent.Protocol)
	}
	return nil
}

func (m *Manager) recordFailure(ctx context.Context, agent Agent, cause error) {
	record, _, err := m.store.Integration(ctx, agent.ID)
	if err != nil {
		return
	}
	record.ID, record.State, record.LastError = agent.ID, StateError, cause.Error()
	record.UpdatedAtMs = m.now().UnixMilli()
	if err := m.store.SaveIntegration(ctx, record); err != nil {
		m.logger.Warn("record a failed integration write", "integration", agent.ID, "error", err)
	}
}

func (m *Manager) appendOp(ctx context.Context, id, action, detail string) {
	op := OpRecord{
		ID: fmt.Sprintf("%s-%d", id, m.now().UnixNano()), IntegrationID: id,
		Action: action, Detail: detail, CreatedAtMs: m.now().UnixMilli(),
	}
	if err := m.store.AppendOp(ctx, op); err != nil {
		m.logger.Warn("record an integration action", "integration", id, "error", err)
	}
}

func stateOrOff(state string) string {
	if state == "" {
		return StateOff
	}
	return state
}
