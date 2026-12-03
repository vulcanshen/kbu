package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	terminu "github.com/vulcanshen/terminu-go"
	"gopkg.in/yaml.v3"
)

// State captures the user's last-known TUI position across restarts.
//
// Separate from Config on purpose. Config is user-authored preferences
// (mouse, editor, pins) — a human hand-edits the YAML and expects kbu
// to leave comments and structure alone. State is auto-recorded runtime
// position (last context / namespace / kind / cursor) written on every
// quit. Mixing them would pollute the user's hand-editable config with
// values kbu mutates automatically and defeat the "config.yaml is my
// document" trust boundary.
//
// Persisted at StatePath() — same config dir as config.yaml but a
// distinct file. YAML for symmetry with the rest of the config layout,
// so a user peeking at it can read / hand-edit if they want.
type State struct {
	// Context is the last-selected kubeconfig context. Empty means no
	// state recorded yet — startup falls through to Config's
	// DefaultContext / kubeconfig current-context.
	Context string `yaml:"context,omitempty"`

	// Namespace is the last-selected namespace scope. Empty is a valid
	// recorded value — it means "all namespaces". The absent/present
	// distinction is carried by whether the whole state.yaml exists at
	// all: a missing file falls through to config default, a present
	// file with an empty Namespace field is an explicit "user was on
	// all-namespaces last time".
	//
	// Superseded by Namespaces (the multi-select set) for writing —
	// Namespace is kept for reading state files written by older kbu
	// versions. See Namespaces.
	Namespace string `yaml:"namespace,omitempty"`

	// Namespaces is the last-selected multi-namespace set. Non-empty is
	// an explicit selection; empty falls back to the legacy single
	// Namespace field, then config default, then all namespaces. On load
	// the set is reconciled against the namespaces that still exist —
	// survivors are kept, and if none survive it falls back to all.
	Namespaces []string `yaml:"namespaces,omitempty"`

	// Kind is the last-selected sidebar entry's KubectlName (e.g.
	// "pods", "deployments", "crontabs.stable.example.com"). Empty
	// falls through to the sidebar's first entry. KubectlName is
	// used instead of the kbu ResourceType constant because it's
	// stable across kbu upgrades (a rename of the internal constant
	// wouldn't invalidate a user's saved state) and it also identifies
	// CRDs unambiguously via their fully-qualified name.
	Kind string `yaml:"kind,omitempty"`

	// ObjectNamespace + ObjectName identifies the row cursor in
	// panel 2. Both empty = no object recorded (fresh startup or
	// a kind with no rows at quit time). When Kind is cluster-scoped
	// (Namespace / Node / etc.), ObjectNamespace stays empty.
	ObjectNamespace string `yaml:"object_namespace,omitempty"`
	ObjectName      string `yaml:"object_name,omitempty"`

	// Panel is the focused panel at quit time — "sidebar", "table",
	// or "detail". Empty falls back to "sidebar" (the fresh-launch
	// default). Stored as a string rather than the Panel int enum so
	// the YAML stays readable and the enum can be reordered without
	// breaking existing state files.
	Panel string `yaml:"panel,omitempty"`

	// Tab is the active Panel 3 tab at quit time — one of the tab
	// names as they appear in DetailModel.tabs (e.g. "Logs",
	// "Relatives", "Events", "Conditions", "History"). Empty falls
	// back to the kind's first tab (default entry behavior). Stored
	// by name rather than index because a tab index is kind-specific
	// — "Events" is index 2 on Pods but index 1 on Namespaces, so
	// the recorded index wouldn't survive a kind switch. Tab names
	// are stable across kbu upgrades AND kinds.
	Tab string `yaml:"tab,omitempty"`

	// Lines is where the user moved the lines between the panels, by
	// screen and terminal size (tdp screen.9): nothing until the user
	// moves one. The lib drops a kept line that no longer fits, with
	// nothing said (E3's one exception), and kbu writes it out with the
	// rest.
	Lines terminu.Lines `yaml:"lines,omitempty"`
}

// Misfits are the values of state.yaml kbu cannot use, each put back to its
// default in s (tdp E3): a panel that is none of kbu's three.
func (s *State) Misfits() []terminu.Misfit {
	var out []terminu.Misfit
	switch s.Panel {
	case "", "sidebar", "table", "detail":
	default:
		out = append(out, terminu.Misfit{Key: "panel", Was: s.Panel, Now: "sidebar"})
		s.Panel = ""
	}
	return out
}

// DefaultState returns an empty State. Used both as the load-file-missing
// fallback and as the seed value main.go passes into NewAppModel when
// state loading errors out — either way the app runs on config defaults.
func DefaultState() *State {
	return &State{}
}

// StatePath returns the full path to the kbu state file. Sits alongside
// config.yaml in ConfigDir() rather than under a subdirectory so the
// user's config-dir stays flat and both files are equally discoverable
// on `ls`.
//
// $KBU__STATE (the family's <APP>__STATE, tdp E2) is a state directory:
// state.yaml goes in it — useful for tests, sandboxed launches, or a
// per-project session. Unset, the state follows ConfigDir() (and so
// $KBU__CONFIG). Whitespace-trimmed for the same reason ConfigDir is: a
// leading space from a copy-pasted .env value would otherwise create a
// literal-space directory.
func StatePath() string {
	if d := strings.TrimSpace(os.Getenv("KBU__STATE")); d != "" {
		return filepath.Join(d, "state.yaml")
	}
	return filepath.Join(ConfigDir(), "state.yaml")
}

// LoadState reads the state file from the default path. A missing file
// is NOT an error — first-ever launch has no state to restore, and the
// caller falls through to config defaults. Malformed YAML IS an error
// so the user notices when their file is corrupt rather than silently
// resetting their session; callers typically log the error and continue
// with DefaultState() so a bad state file can't lock the user out of
// kbu.
func LoadState() (*State, error) {
	return LoadStateFrom(StatePath())
}

// LoadStateFrom reads the state file at the given path. Split from
// LoadState so tests can drive a tempdir without touching the real
// ConfigDir().
func LoadStateFrom(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultState(), nil
		}
		return nil, fmt.Errorf("reading state file %s: %w", path, err)
	}
	s := DefaultState()
	if err := yaml.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parsing state file %s: %w", path, err)
	}
	return s, nil
}

// Save persists the state to the default path via the same atomic
// write pattern as Config.Save — tempfile in the target dir, then
// rename. Reason to match Config: state.yaml gets rewritten on every
// quit, and a crash mid-write must not leave a half-written file that
// fails to parse on next startup (which would be worse than losing the
// session position because the LoadStateFrom error path is fatal for
// the caller unless they explicitly ignore it).
func (s *State) Save() error {
	return s.SaveTo(StatePath())
}

// SaveTo writes the state to the given path. Same atomic semantics as
// Save; separated so tests can target a tempdir.
func (s *State) SaveTo(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating state dir %s: %w", dir, err)
	}
	data, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Errorf("marshalling state: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".state.*.yaml")
	if err != nil {
		return fmt.Errorf("creating state tempfile in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("writing state tempfile: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("closing state tempfile: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("renaming state tempfile to %s: %w", path, err)
	}
	return nil
}
