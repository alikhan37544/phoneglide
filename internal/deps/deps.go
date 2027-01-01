// Package deps automatically provisions PhoneGlide's host dependencies into a
// per-user managed directory (adb, scrcpy 5.x, pymobiledevice3) without
// requiring administrator rights.
package deps

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/tools"
)

const (
	DepADB          = "adb"
	DepScrcpy       = "scrcpy"
	DepPyMobile     = "pymobiledevice3"
	StateMissing    = "missing"
	StatePending    = "pending"
	StateDownload   = "downloading"
	StateExtract    = "extracting"
	StateVerify     = "verifying"
	StateInstalling = "installing"
	StateInstalled  = "installed"
	StateError      = "error"
)

type taskState struct {
	state    string
	progress int
	message  string
	err      string
}

// Manager tracks and runs background dependency installation.
type Manager struct {
	dir        string
	mu         sync.Mutex
	running    bool
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	tasks      map[string]taskState
	generation atomic.Uint64
}

func NewManager(dir string) *Manager {
	if strings.TrimSpace(dir) == "" {
		dir = tools.ManagedDir()
	}
	return &Manager{dir: dir, tasks: map[string]taskState{}}
}

func (m *Manager) Dir() string { return m.dir }

// Generation changes whenever an install attempt finishes so callers can
// invalidate cached tool status.
func (m *Manager) Generation() uint64 { return m.generation.Load() }

// Start launches a background install pass for missing dependencies. It
// returns false when an install pass is already running.
func (m *Manager) Start(ctx context.Context, force bool) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return false
	}
	m.running = true
	m.tasks = map[string]taskState{}
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.wg.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.wg.Done()
		defer cancel()
		defer func() {
			m.mu.Lock()
			m.running = false
			m.cancel = nil
			m.generation.Add(1)
			m.mu.Unlock()
		}()
		m.run(runCtx, force)
	}()
	return true
}

// Close cancels any running install and waits briefly for it to settle.
func (m *Manager) Close() {
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// InstallMissing runs the dependency installer synchronously (useful for
// tests and non-UI callers).
func (m *Manager) InstallMissing(ctx context.Context, force bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.tasks = map[string]taskState{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.running = false
		m.generation.Add(1)
		m.mu.Unlock()
	}()
	m.run(ctx, force)
}

func (m *Manager) run(ctx context.Context, force bool) {
	status := tools.Status()
	if force || !scrcpySatisfied(status) {
		if ctx.Err() == nil {
			m.finishItem(DepScrcpy, m.installScrcpy(ctx))
		} else {
			m.finishItem(DepScrcpy, ctx.Err())
		}
	}
	if _, ok := tools.Look("PHONEGLIDE_ADB", "adb"); force || !ok {
		if ctx.Err() == nil {
			m.finishItem(DepADB, m.installPlatformTools(ctx))
		} else {
			m.finishItem(DepADB, ctx.Err())
		}
	}
	if _, ok := tools.Look("PHONEGLIDE_PYMOBILEDEVICE3", "pymobiledevice3"); force || !ok {
		if ctx.Err() == nil {
			m.finishItem(DepPyMobile, m.installPyMobile(ctx))
		} else {
			m.finishItem(DepPyMobile, ctx.Err())
		}
	}
}

func (m *Manager) finishItem(id string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.tasks[id] = taskState{state: StateError, err: cleanError(err)}
		return
	}
	prev := m.tasks[id]
	message := prev.message
	if message == "" {
		message = "Installed"
	}
	m.tasks[id] = taskState{state: StateInstalled, progress: 100, message: message}
	m.generation.Add(1)
}

func cleanError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if len(msg) > 700 {
		msg = msg[:700] + "…"
	}
	return msg
}

func (m *Manager) update(id, state string, progress int, message string) {
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	m.mu.Lock()
	m.tasks[id] = taskState{state: state, progress: progress, message: message}
	m.mu.Unlock()
}

func (m *Manager) fail(id string, err error) error {
	m.finishItem(id, err)
	return err
}

var scrcpyVersionRe = regexp.MustCompile(`(?i)scrcpy\s+(\d+)`)

func scrcpyVersionSatisfied(version string) bool {
	m := scrcpyVersionRe.FindStringSubmatch(strings.TrimSpace(version))
	if len(m) != 2 {
		// Fail closed: an empty/unrecognized version means the binary could not
		// be probed and must be treated as missing/reparable.
		return false
	}
	major, err := strconv.Atoi(m[1])
	if err != nil {
		return false
	}
	return major >= 5
}

func scrcpySatisfied(t model.Tools) bool {
	return t.Scrcpy && scrcpyVersionSatisfied(t.ScrcpyVersion)
}

func isBusyState(state string) bool {
	switch state {
	case StatePending, StateDownload, StateExtract, StateVerify, StateInstalling:
		return true
	}
	return false
}

func managedPath(dir, path string) bool {
	if dir == "" || path == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

// Snapshot merges the known tool status with live install progress.
func (m *Manager) Snapshot(t model.Tools) model.Dependencies {
	m.mu.Lock()
	running := m.running
	tasks := make(map[string]taskState, len(m.tasks))
	for k, v := range m.tasks {
		tasks[k] = v
	}
	m.mu.Unlock()

	type def struct {
		id, name, description string
		installed             bool
		required              bool
		envName, fallback     string
		version               string
	}
	defs := []def{
		{
			id: DepScrcpy, name: "scrcpy 5.x", description: "Android mirroring and app windows",
			installed: scrcpySatisfied(t), required: true, envName: "PHONEGLIDE_SCRCPY", fallback: "scrcpy", version: t.ScrcpyVersion,
		},
		{
			id: DepADB, name: "ADB", description: "Android discovery and wireless pairing",
			installed: t.ADB, required: true, envName: "PHONEGLIDE_ADB", fallback: "adb",
		},
		{
			id: DepPyMobile, name: "pymobiledevice3", description: "iPhone discovery and CoreDevice features",
			installed: t.PyMobile, required: false, envName: "PHONEGLIDE_PYMOBILEDEVICE3", fallback: "pymobiledevice3",
		},
	}

	items := make([]model.Dependency, 0, len(defs))
	installing := running
	ready := true
	for _, d := range defs {
		path := tools.Resolve(d.envName, d.fallback)
		item := model.Dependency{
			ID:          d.id,
			Name:        d.name,
			Description: d.description,
			Required:    d.required,
			Installed:   d.installed,
			Managed:     managedPath(m.dir, path),
			Version:     d.version,
			Path:        path,
		}
		if d.installed {
			item.State = StateInstalled
			item.Progress = 100
		} else {
			if d.required {
				ready = false
			}
			task, ok := tasks[d.id]
			if ok {
				item.State = task.state
				item.Progress = task.progress
				item.Message = task.message
				item.Error = task.err
			} else {
				item.State = StateMissing
				if running {
					item.Message = "Waiting to install…"
				} else {
					item.Message = "Missing"
				}
			}
			if isBusyState(item.State) {
				installing = true
			}
		}
		items = append(items, item)
	}
	return model.Dependencies{
		ManagedDir: m.dir,
		Installing: installing,
		Ready:      ready,
		Items:      items,
	}
}
