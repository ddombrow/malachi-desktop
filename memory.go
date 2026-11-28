package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ddombrow/malachi-memory/memory"
	"github.com/ddombrow/malachi/coding"
)

// Memory: the agent reaches malachi-memory as an MCP server that is this
// very binary run with memoryServerArg (main dispatches it before the GUI
// starts), handed to each session through coding.Options.ExtraMCPServers.
// malachi sandboxes it like any MCP server. The app's Memory panel opens the
// same database directly; malachi-memory opens it only around each call, so
// both, and any other malachi-memory servers, can share it.
//
// Memories are scoped: a session sees its project's memories and global
// ones, and stores in its project. The app works out the project's scope
// (projectScope) and hands it to the server in MEMORY_SCOPE, because the
// sandboxed server cannot read the project to do so itself. Project-less
// chats are global.

// memoryServerArg makes the binary serve malachi-memory on stdio.
const memoryServerArg = "--memory-mcp"

// memoryServerName is the MCP server's name in sessions; the agent sees its
// tools as mcp__memory__remember and so on. A server of the same name in
// the user's mcp.json wins.
const memoryServerName = "memory"

// runMemoryServer serves malachi-memory on stdin/stdout if the process was
// started for that, and exits; otherwise it returns.
func runMemoryServer() {
	if len(os.Args) != 2 || os.Args[1] != memoryServerArg {
		return
	}
	path := os.Getenv("MEMORY_DB_PATH")
	if path == "" {
		fmt.Fprintln(os.Stderr, "malachi-desktop memory: MEMORY_DB_PATH is not set")
		os.Exit(2)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "malachi-desktop memory:", err)
		os.Exit(1)
	}
	db, err := memory.NewDb(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "malachi-desktop memory:", err)
		os.Exit(1)
	}
	if scope := os.Getenv("MEMORY_SCOPE"); scope != "" {
		if db, err = db.InScope(scope); err != nil {
			fmt.Fprintln(os.Stderr, "malachi-desktop memory:", err)
			os.Exit(2)
		}
	}
	if err := memory.Serve(db, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "malachi-desktop memory:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// memoryDBPath keeps the database with the app's other data (appDataDir),
// so the app is self-contained: ~/.local/share/malachi-desktop/memory on
// Linux, ~/Library/Application Support/malachi-desktop/memory on macOS. A
// malachi-memory server configured for the CLI can share it by pointing
// MEMORY_DB_PATH here.
func memoryDBPath() (string, error) {
	base, err := appDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "memory", "memory.pebble"), nil
}

// projectScope is the memory scope of a session in cwd: global for the
// project-less chat directory, else the project's (malachi-memory's
// ProjectScope: the git origin remote, or the repository's path).
func projectScope(cwd string) string {
	if chat, err := chatDir(); err == nil && filepath.Clean(cwd) == chat {
		return memory.GlobalScope
	}
	scope, err := memory.ProjectScope(cwd)
	if err != nil {
		return memory.GlobalScope
	}
	return scope
}

// memoryServerConfig is the MCP server added to sessions in scope while
// memory is on.
func memoryServerConfig(scope string) (coding.MCPServerConfig, error) {
	exe, err := os.Executable()
	if err != nil {
		return coding.MCPServerConfig{}, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	db, err := memoryDBPath()
	if err != nil {
		return coding.MCPServerConfig{}, err
	}
	// The sandboxed server may write only inside its writable root, so it
	// cannot create that root itself: the app creates it first.
	if err := os.MkdirAll(filepath.Dir(db), 0o700); err != nil {
		return coding.MCPServerConfig{}, err
	}
	direct := false
	return coding.MCPServerConfig{
		Command:     exe,
		Args:        []string{memoryServerArg},
		Description: "Notes about the user and their projects that persist between sessions",
		Env:         map[string]string{"MEMORY_DB_PATH": db, "MEMORY_SCOPE": scope},
		// The server process may read its own binary's directory (the home
		// directory is private in the sandbox) and write only the database.
		Readable: []string{filepath.Dir(exe)},
		Writable: []string{filepath.Dir(db)},
		Deferred: &direct, // offer remember/recall directly, not via scripts
	}, nil
}

// ---- the Memory panel's view of the database ----

// MemoryItem is one memory as the panel shows it.
type MemoryItem struct {
	ID      string   `json:"id"` // 26-character ULID
	Text    string   `json:"text"`
	Topics  []string `json:"topics"`
	Created int64    `json:"created"` // Unix ms
	Scope   string   `json:"scope"`   // "global" or e.g. "project:github.com/ddombrow/malachi"
}

// TopicCount is a topic and how many memories are about it.
type TopicCount struct {
	Name  string `json:"name"`
	Count string `json:"count"`
}

// MemoryState is what the panel shows in its header.
type MemoryState struct {
	Enabled bool   `json:"enabled"`
	Path    string `json:"path"`
	Exists  bool   `json:"exists"` // the database has been created
	// Scope is the open session's: where the agent and the panel store new
	// memories. Global with no session or in a project-less chat.
	Scope string `json:"scope"`
}

// The panel's views: what the agent in the open session sees (its scope and
// global), or every scope.
const (
	memoryViewSession = "session"
	memoryViewAll     = "all"
)

var (
	memDBMu sync.Mutex
	memDB   *memory.Db
)

// memoryDB opens (once) the shared database, creating it if create is set;
// without create, a database that does not exist yet yields nil. It runs in
// the global scope; see view.
func memoryDB(create bool) (*memory.Db, error) {
	memDBMu.Lock()
	defer memDBMu.Unlock()
	if memDB != nil {
		return memDB, nil
	}
	path, err := memoryDBPath()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		if !create {
			return nil, nil
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
	}
	db, err := memory.NewDb(path)
	if err != nil {
		return nil, err
	}
	memDB = db
	return db, nil
}

// sessionScope is the memory scope of the open session, or global.
func (m *MalachiService) sessionScope() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == nil {
		return memory.GlobalScope
	}
	return m.proc.scope
}

// view returns db as the panel's view shows it.
func (m *MalachiService) view(db *memory.Db, view string) (*memory.Db, error) {
	switch view {
	case memoryViewAll:
		return db.AllScopes(), nil
	case memoryViewSession, "":
		return db.InScope(m.sessionScope())
	default:
		return nil, fmt.Errorf("unknown memory view %q", view)
	}
}

// MemoryState reports whether memory is on, where the database is, and the
// open session's scope.
func (m *MalachiService) MemoryState() (MemoryState, error) {
	st, _ := m.GetSettings()
	path, err := memoryDBPath()
	if err != nil {
		return MemoryState{}, err
	}
	_, statErr := os.Stat(path)
	return MemoryState{Enabled: st.Memory == "on", Path: path, Exists: statErr == nil, Scope: m.sessionScope()}, nil
}

// MemoryList returns memories in view ("session" or "all") matching query
// (BM25 search) or about topic, else the most recent, up to limit.
func (m *MalachiService) MemoryList(query, topic string, limit int, view string) ([]MemoryItem, error) {
	out := []MemoryItem{}
	db, err := memoryDB(false)
	if err != nil || db == nil {
		return out, err
	}
	if db, err = m.view(db, view); err != nil {
		return out, err
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var found []memory.Memory
	_, err = db.View(func(s *memory.Store) (string, error) {
		var err error
		switch {
		case strings.TrimSpace(query) != "":
			found, err = s.Search(query, limit)
		case topic != "":
			found, err = s.About(topic, limit)
		default:
			found, err = s.Recent(limit)
		}
		return "", err
	})
	if err != nil {
		return out, err
	}
	for _, f := range found {
		topics := f.Topics
		if topics == nil {
			topics = []string{}
		}
		out = append(out, MemoryItem{ID: f.ID.String(), Text: f.Text, Topics: topics, Created: f.Created * 1000, Scope: f.Scope})
	}
	return out, nil
}

// MemoryTopics lists every topic in view with its count.
func (m *MalachiService) MemoryTopics(view string) ([]TopicCount, error) {
	out := []TopicCount{}
	db, err := memoryDB(false)
	if err != nil || db == nil {
		return out, err
	}
	if db, err = m.view(db, view); err != nil {
		return out, err
	}
	var pairs [][2]string
	_, err = db.View(func(s *memory.Store) (string, error) {
		var err error
		pairs, err = s.Topics("")
		return "", err
	})
	for _, p := range pairs {
		out = append(out, TopicCount{Name: p[0], Count: p[1]})
	}
	return out, err
}

// MemoryRemember stores a memory the user typed into the panel, in the open
// session's scope, or global if global is set.
func (m *MalachiService) MemoryRemember(text string, topics []string, global bool) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("nothing to remember")
	}
	db, err := memoryDB(true)
	if err != nil {
		return "", err
	}
	if db, err = db.InScope(m.sessionScope()); err != nil {
		return "", err
	}
	var id memory.ID
	_, err = db.With(func(s *memory.Store) (string, error) {
		var err error
		if global {
			id, err = s.RememberGlobal(text, topics)
		} else {
			id, err = s.Remember(text, topics)
		}
		return "", err
	})
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// MemoryMove puts a memory in another scope: global, or the open session's.
func (m *MalachiService) MemoryMove(idText string, global bool) error {
	id, err := memory.ParseID(idText)
	if err != nil {
		return err
	}
	db, err := memoryDB(false)
	if err != nil || db == nil {
		return err
	}
	scope := memory.GlobalScope
	if !global {
		if scope = m.sessionScope(); scope == memory.GlobalScope {
			return errors.New("no project is open to move the memory to")
		}
	}
	_, err = db.Move(id, scope)
	return err
}

// MemoryForget deletes a memory in any scope: the panel shows them all.
func (m *MalachiService) MemoryForget(idText string) error {
	id, err := memory.ParseID(idText)
	if err != nil {
		return err
	}
	db, err := memoryDB(false)
	if err != nil || db == nil {
		return err
	}
	_, err = db.AllScopes().With(func(s *memory.Store) (string, error) {
		_, err := s.Forget(id)
		return "", err
	})
	return err
}
