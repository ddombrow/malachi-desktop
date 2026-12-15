<p align="center">
  <img src="build/appicon.svg" alt="malachi logo" width="128">
</p>

<h1 align="center">malachi-desktop</h1>

<p align="center">
  A desktop app for the <a href="https://github.com/ddombrow/malachi">malachi</a> coding agent, with malachi built in.<br>
  Built with Wails 3 (Go + Svelte 5).
</p>

malachi is built in: the app imports it as a Go module (pinned in `go.mod`)
and runs malachi's own RPC server in-process, over in-memory pipes, for the
project you open. The Go side (`malachiservice.go`) writes commands and
matches responses by id; every other record is emitted to the webview as a
`malachi:event`, exactly as a client of `malachi -mode rpc` would see them.
All of the agent's rules — one run at a time, steering, the sandbox, project
trust — stay in malachi. No separate malachi install is needed; provider
keys are read from `~/.malachi/.env` as the CLI does.

On Linux, malachi's sandbox runs each command by re-launching the current
binary in a helper mode, so `main` hands control to
`sandbox.MaybeRunHelper()` before anything else, as malachi's own `main`
does. To pick up a newer malachi, bump it in `go.mod` and rebuild.

```text
main.go                 sandbox helper hook, Wails app + window
malachiservice.go       runs malachi's RPC server in-process, lists sessions
settings.go             the app's own model/thinking preferences
platform.go             macOS login-shell PATH, app data directory
memory.go               malachi-memory: --memory-mcp server mode, panel API
diff.go                 the working tree's diff, for the diff pane
frontend/src/App.svelte layout: sidebar, transcript, composer, status bar
frontend/src/lib/
  session.svelte.ts     client-side session model fed by RPC events
  ToolCard.svelte       one tool call: summary, args, diff, output
  MemoryPanel.svelte    browse, search, add and forget memories
  DiffPane.svelte       uncommitted changes beside the transcript
  patch.ts              unified patch → files, hunks, numbered lines, changed words
  highlight.ts          highlight.js, loaded lazily, one chunk per language
  markdown.ts           marked + DOMPurify (model output is untrusted)
```

## Run

```sh
go install -tags gtk3 github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0   # once
wails3 dev      # hot-reload dev mode
wails3 build    # bin/malachi-desktop
wails3 task vet
wails3 task test
```

On Linux, use those tasks or pass `-tags gtk3` to `go vet` and `go test`
yourself; without the tag Wails looks for webkitgtk-6.0. Both also need
`frontend/dist`, which a build creates.

The app's version is `info.version` in `build/config.yml`; it shows at the
bottom of the sidebar with malachi's. After bumping it, run
`wails3 task common:update:build-assets` so the platform metadata follows.

On Linux, `wails3 task install:desktop` builds and installs the app to
`~/.local/bin` with its `.desktop` file and icons (`uninstall:desktop`
removes them). Wayland docks only show the app's icon once that is
installed: they match the window's app id, `io.github.ddombrow.malachi-desktop`,
to an installed `.desktop` file.

`wails3 task linux:package` builds an AppImage and `.deb`/`.rpm`/Arch
packages into `bin/` (or one at a time: `linux:create:deb` and so on). They
are defined by `build/linux/nfpm/malachi.yaml` (Wails' generated `nfpm.yaml`
is unused) and install the same app id, desktop file and icons as
`install:desktop`, with the version from `build/config.yml`.

On macOS (13 or later, with the Xcode command line tools), install
`wails3` without `-tags gtk3`, then `wails3 task darwin:package` builds an
ad-hoc signed `bin/malachi-desktop.app`; `darwin:package:dmg` wraps it in a
`.dmg` and `darwin:package:universal` builds for both Apple Silicon and
Intel. An ad-hoc signed app runs on the Mac that built it. Before sharing
it, sign and notarize it with a Developer ID (`wails3 setup`, then
`darwin:sign:notarize`), or Gatekeeper will block it on other Macs.

On Linux the build uses GTK3 + webkit2gtk-4.1 (`EXTRA_TAGS` defaults to
`gtk3` in `Taskfile.yml`); install `webkitgtk-6.0` and pass
`EXTRA_TAGS=nogtk3` to use Wails' default GTK4 backend instead.

## Using it

The app opens straight into a chat with no project. malachi always needs a
working directory, so these chats run in an empty one of the app's own,
`$XDG_DATA_HOME/malachi-desktop/chat` (default `~/.local/share/…`; on macOS
`~/Library/Application Support/malachi-desktop/chat`), and are
listed in the sidebar like any project's sessions. **Open project…** in the
sidebar switches to a project, continuing its latest session; ✕ goes back to
chatting.

**Recent projects** in the sidebar are read from malachi's own session
history (`~/.malachi/sessions/*/…jsonl`, whose first record names its `cwd`),
so projects you used from the TUI show up too. Temporary directories,
directories inside a hidden one, the chat directory, and directories that no
longer exist are left out.

- **Enter** sends; while the agent works, Enter steers it, **Alt+Enter**
  queues a follow-up, **Esc** or ■ stops it.
- Slash commands: `/new`, `/compact [note]`, `/model [provider/]id`,
  `/thinking level`, `/network on|off`, `/allow-read dir`, `/allow-write dir`,
  `/trust yes|no`, `/plan [on|off]`, `/diff`.
- **Shift+Tab** in the message box, **plan** in the status bar or `/plan`
  switches malachi's plan mode: the project becomes read-only and the write
  and edit tools are off, so the agent can only investigate and propose.
  It applies to the session, not to later launches, cannot be switched while
  the agent works, and stops running background jobs when turned on.
- The sidebar lists this project's saved sessions (click to switch),
  background jobs and MCP servers. The status bar holds the model and
  thinking pickers, the sandbox network toggle, the context meter, and
  malachi's stderr log.

## Changes

**± Changes** in a project's sidebar, **Ctrl+G** or `/diff` opens a pane
beside the transcript (over it in a narrow window) showing what changed in
the project's repository since its last commit: staged, unstaged and
untracked files, as malachi's TUI diff pane does. A summary of the files
comes first, then each file's diff with line numbers, syntax highlighting
and the changed words marked. **Ask** attaches that file's diff to your next message. The pane
refreshes after every tool call and run, and remembers whether it was open.

The diff comes from malachi's `Session.WorkingTreeDiff`, which runs git as
its git tool does: sandboxed and read-only. The RPC protocol has no command
for it, so `diff.go` calls it on the session the in-process server is
driving.

Highlighting is highlight.js's core, loaded the first time the pane
highlights a file, and each language a separate chunk loaded the first
time a file in it is shown; only the languages listed in `highlight.ts`
are built. Files over 4,000 lines or 300 KB are shown plain.

## Memory

**🧠 Memory** in the sidebar opens a panel over what malachi remembers between
sessions: search, filter by topic, add, and forget. Its switch (off by
default) gives every session [malachi-memory](https://github.com/ddombrow/malachi-memory)'s
`remember`, `recall`, `forget` and `topics` tools; turning it on or off
reopens the current session to apply it.

The memory server is this same binary run with `--memory-mcp` (`memory.go`),
handed to sessions through malachi's `ExtraMCPServers`, so malachi sandboxes
it like any MCP server: it may write only the database directory. A
`memory` server in your own `~/.malachi/mcp.json` takes precedence. The
database lives with the app's other data, in `memory/memory.pebble` under
`~/.local/share/malachi-desktop` (macOS: `~/Library/Application
Support/malachi-desktop`); point a CLI malachi-memory's `MEMORY_DB_PATH`
there to share it. malachi-memory opens it only around each call, so the
panel, the app's sessions and other servers can use it at once.

Memories are scoped by project. A session sees its project's memories and
global ones, and stores in its project unless the agent marks a memory
global (for preferences that apply everywhere); project-less chats are
global. The project's scope comes from its git `origin` remote, so every
clone shares one (`project:github.com/ddombrow/malachi`), or from its path
without one. The app works it out when it opens the project and passes it
to the server in `MEMORY_SCOPE`, since the sandboxed server cannot read the
project itself. A `memory` server of your own in `mcp.json` gets no scope
from the app; give it `MEMORY_SCOPE`, or `auto` if it may read the project.

The panel shows what the agent sees in the open project, or every
project's memories. Memories from elsewhere carry their scope; **→ global**
and **→ project** move one, and **Everywhere** adds one globally. Memories
saved before scopes are global; move the project-specific ones from here.

## macOS

The window's title bar is hidden and the page runs under it; the sidebar
and main area start below the window buttons. An app started from the Dock
or Finder gets macOS's bare default `PATH`, so at startup the app adopts your
login shell's `PATH` (`$SHELL -i -l`), letting malachi's commands find
Homebrew, Go, Node and the rest. Builds need a Mac with Xcode's command-line
tools; unsigned builds are blocked by Gatekeeper until signed and notarized.

## Settings

The model, thinking level and code mode you pick in the status bar are
remembered in
`$XDG_CONFIG_HOME/malachi-desktop/settings.json` (default `~/.config/…`; on
macOS `~/Library/Application Support/…`) and
applied to every session the app starts or switches to (like the CLI's
`-model`/`-thinking` flags, they win over the model a resumed session used). malachi's own `~/.malachi/settings.json` is
never written; it still supplies the default until you pick something here.

## Icon

`build/make_logo.py` draws the emblem (`build/logo.svg`) and the app icon
(`build/appicon.svg`) from exact geometry. After changing it, regenerate the
rest:

```sh
python3 build/make_logo.py build
rsvg-convert -w 1024 -h 1024 build/appicon.svg -o build/appicon.png
rsvg-convert -w 256 -h 256 build/appicon.svg -o frontend/public/appicon.png
rsvg-convert -w 256 -h 256 build/appicon.svg -o build/linux/icons/256x256.png
rsvg-convert -w 512 -h 512 build/appicon.svg -o build/linux/icons/512x512.png
wails3 task common:generate:icons    # Windows .ico, macOS .icns
```

## License

MIT — see [LICENSE](LICENSE). Bundles the Inter font under the SIL Open Font License (`frontend/Inter Font License.txt`)
and [malachi-memory](https://github.com/ddombrow/malachi-memory) under the Apache License 2.0
([licenses/malachi-memory-LICENSE](licenses/malachi-memory-LICENSE)).
