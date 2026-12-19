# `ghv` Architecture & Codebase Guide

> **Complete technical reference** covering 100% of the repository layout, internal packages, external dependencies (with GitHub links), architectural diagrams, data flows, UI workbench anatomy, and performance engineering.

---

## 1. High-Level System Architecture

`ghv` is a single-binary, pure-Go terminal application built on the **Elm Architecture** (`Model → Update → View`) via Bubble Tea. It decouples **data sources** (GitHub PRs vs. local Git) from the **diff/syntax engine** and the **VS Code Workbench TUI** through composable Go interfaces.

```mermaid
flowchart TB
    User["Terminal User<br/>(Keyboard + Full Mouse Motion)"] --> CLI["cmd/ghv/main.go<br/>CLI Subcommand & Mode Router"]

    CLI --> Config["internal/config<br/>~/.config/ghv/config.toml"]
    CLI --> Auth["internal/auth<br/>GH_TOKEN / GITHUB_TOKEN / gh auth token"]

    CLI -- "PR / URL / Auto-detect" --> GH["internal/github<br/>GraphQL + REST Client & PRProvider"]
    CLI -- "Local diff / show / Working Tree" --> Git["internal/git<br/>Local git diff/add/reset/show Provider"]

    Auth --> GH

    GH & Git --> Model["internal/model<br/>DiffSource • ReviewableSource • OverviewSource • StageableSource"]

    Model --> Engine["internal/diff<br/>Parser • Split Aligner • Word Diff • Chroma LRU • VirtualDoc • Overview Ruler"]
    Theme["internal/theme<br/>VS Code Dark+ / Light+ / HC Palettes & Icons"] --> WB

    Engine --> WB["internal/ui/workbench<br/>Root Bubble Tea Model (Tabs • Sashes • Mouse Router • Status Bar)"]

    subgraph Workbench["VS Code Workbench UI Packages (internal/ui/*)"]
        AB["activitybar<br/>Far-left 4-col Icon Strip"]
        SB["sidebar<br/>Staged/Changes Tree • PR Explorer • Search • Checks • Settings"]
        DE["diffeditor<br/>Virtualized Split/Unified Diff • Hover + Gutter • Inline Threads • Find"]
        CE["codeeditor<br/>Built-in In-Terminal Syntax-Highlighted Code Editor"]
        DT["description<br/>Glamour Markdown PR Description Tab"]
        OV["overlays<br/>Unified Ctrl+P / > Palette • Finish Review Modal • Help"]
    end

    WB --> Workbench
```

---

## 2. Complete Repository Structure (100% File Map)

Every file in `/home/dhanush/tools/github-viewer`:

```text
github-viewer/
├── go.mod                                  # Go 1.27 module definition & direct dependencies
├── go.sum                                  # Cryptographic checksums for all Go modules
├── Makefile                                # Build, install, test (-race), bench, and clean targets
├── README.md                               # End-user installation, usage, shortcuts & config guide
├── architect.md                            # This architecture & package reference document
├── ghv                                     # Compiled local native binary (~17 MB, stripped)
│
├── cmd/
│   └── ghv/
│       └── main.go                         # CLI entrypoint (ghv, pr, prs, diff, show, --help, --version)
│
└── internal/
    ├── model/
    │   └── types.go                        # Shared domain structs & 4 composable source interfaces
    │
    ├── auth/
    │   ├── auth.go                         # Token resolution (env / gh CLI), git remote & PR URL parser
    │   └── auth_test.go                    # Unit tests for SSH/HTTPS remote URLs & PR target parsing
    │
    ├── config/
    │   └── config.go                       # Optional TOML loader (~/.config/ghv/config.toml) + defaults
    │
    ├── theme/
    │   └── theme.go                        # VS Code Dark+, Light+, High Contrast palettes & file icons
    │
    ├── diff/
    │   ├── parser.go                       # Multi-file & single-file unified diff parser
    │   ├── align.go                        # Side-by-side hunk aligner with LineFiller rows
    │   ├── worddiff.go                     # Character/word-level intra-line diff span computation
    │   ├── highlight.go                    # Chroma v2 highlighter + LRU token cache + ANSI RGB renderer
    │   ├── virtual.go                      # Flat VirtualDocument row builder & F7 hunk navigation
    │   ├── ruler.go                        # Interactive VS Code Overview Ruler scrollbar math
    │   └── diff_test.go                    # Unit tests + 10,000-line viewport render benchmark
    │
    ├── git/
    │   ├── provider.go                     # Local git DiffSource & StageableSource (staged/unstaged/untracked)
    │   └── provider_test.go                # Integration tests on temp git repos (diff, show, stage/unstage)
    │
    ├── github/
    │   ├── client.go                       # Pure net/http GitHub GraphQL & REST API client
    │   ├── provider.go                     # PRProvider implementing DiffSource + ReviewableSource + OverviewSource
    │   └── provider_test.go                # Mocked httptest GraphQL/REST tests for PR load & mutations
    │
    └── ui/
        ├── activitybar/
        │   └── activitybar.go              # Far-left 4-col VS Code Activity Bar & mouse hit-testing
        ├── sidebar/
        │   ├── tree.go                     # Compact folder tree, Staged/Changes sections, Viewed [✓], Commits
        │   ├── panels.go                   # PR Explorer, Cross-Diff Search (Ctrl+Shift+F), Checks, Settings
        │   └── tree_test.go                # Unit tests for compact folder collapsing & Staged/Changes sections
        ├── diffeditor/
        │   └── editor.go                   # Virtualized Split/Unified diff, breadcrumbs, gutter [+], threads, Find
        ├── codeeditor/
        │   ├── editor.go                   # Built-in in-terminal code editor (syntax highlight, undo, Ctrl+S)
        │   └── editor_test.go              # Unit tests for editing, auto-indent, undo, and disk save
        ├── description/
        │   └── description.go              # VS Code PR Description tab (glamour Markdown + CI checks + metadata)
        ├── overlays/
        │   └── overlays.go                 # Unified Quick Input (Ctrl+P / > Palette), Finish Review, Help modal
        └── workbench/
            ├── workbench.go                # Root Bubble Tea model (tabs, sashes, mouse routing, async cmds, Status Bar)
            └── workbench_test.go           # Unit tests for Preview vs. Pinned tabs & full workbench render
```

---

## 3. External Packages & GitHub Links

`ghv` uses **7 direct pure-Go dependencies** (zero CGO, zero external runtime dependencies):

| Package | Version | GitHub Repository | Purpose in `ghv` |
|---|---|---|---|
| `github.com/charmbracelet/bubbletea` | `v1.3.11` | https://github.com/charmbracelet/bubbletea | Core TUI Elm-architecture event loop (`Init`/`Update`/`View`), alt-screen buffer, and `WithMouseAllMotion()` for hover, click, drag, and wheel events. |
| `github.com/charmbracelet/lipgloss` | `v1.1.1` | https://github.com/charmbracelet/lipgloss | Declarative terminal layout (`JoinHorizontal`, `Place`), borders, padding, and VS Code Dark+/Light+/High Contrast color styling. |
| `github.com/charmbracelet/bubbles` | `v1.0.1` | https://github.com/charmbracelet/bubbles | Reusable TUI input widgets: `textinput` (Quick Input, Find widget, Cross-Diff Search) and `textarea` (inline PR comment composer, Finish Review modal). |
| `github.com/alecthomas/chroma/v2` | `v2.27.0` | https://github.com/alecthomas/chroma | Fast syntax tokenization for 250+ programming languages, wrapped by `internal/diff/highlight.go` with per-extension lexer caching and a bounded 4,096-line LRU cache. |
| `github.com/charmbracelet/glamour` | `v1.0.1` | https://github.com/charmbracelet/glamour | Terminal Markdown rendering with word-wrapping for GitHub Pull Request descriptions inside the `Description` editor tab. |
| `github.com/sergi/go-diff` | `v1.4.5` | https://github.com/sergi/go-diff | Myers diff + semantic cleanup (`diffmatchpatch`) used to compute exact intra-line (word/character-level) highlight spans on modified lines. |
| `github.com/BurntSushi/toml` | `v1.6.0` | https://github.com/BurntSushi/toml | Decodes optional user configuration from `~/.config/ghv/config.toml` (theme, default diff mode, Nerd Font icons, tab width, sidebar width). |

---

## 4. Detailed Package Breakdown

### `cmd/ghv` — CLI Entrypoint
- **[main.go](file:///home/dhanush/tools/github-viewer/cmd/ghv/main.go)**: Parses subcommands without heavy CLI frameworks to keep cold startup under 30ms:
  - `ghv`: Checks if the current git branch has an open GitHub PR (via `FindOpenPRForBranch`); if so, opens that PR. Otherwise loads the local working-tree diff (`Staged Changes` + `Changes` + untracked files).
  - `ghv pr <target>`: Accepts `#123`, `123`, `owner/repo#123`, or full GitHub PR URLs.
  - `ghv prs [--state open|closed|all] [--repo owner/repo]`: Launches the workbench focused on the VS Code PR Explorer sidebar.
  - `ghv diff [git-diff-args...]`: Inspects local working tree, `--staged`, or arbitrary git ranges (`main..HEAD`).
  - `ghv show [commit]`: Inspects any local commit (defaults to `HEAD`).

### `internal/model` — Composable Interfaces & Domain Types
- **[types.go](file:///home/dhanush/tools/github-viewer/internal/model/types.go)**: Defines all shared structs (`FileEntry`, `FileDiff`, `DiffHunk`, `DiffLine`, `ReviewThread`, `ReviewComment`, `CheckRun`, `CommitInfo`, `PRSummary`, `PRMetadata`) and four composable interfaces:

```mermaid
classDiagram
    class DiffSource {
        <<interface>>
        +Title() string
        +Subtitle() string
        +IsGitHub() bool
        +BranchLabel() string
        +Files() []FileEntry
        +LoadPatch(ctx, key) (string, error)
        +LoadFileLines(ctx, path, side, start, end) ([]string, error)
    }
    class ReviewableSource {
        <<interface>>
        +ThreadsForFile(path) []ReviewThread
        +PendingReview() *PendingReview
        +ToggleViewed(ctx, path, viewed) error
        +AddComment(ctx, path, side, start, line, body, asReview) (ReviewThread, error)
        +ReplyThread(ctx, threadID, body) (ReviewComment, error)
        +ResolveThread(ctx, threadID, resolve) error
        +SubmitReview(ctx, event, body) error
    }
    class OverviewSource {
        <<interface>>
        +Metadata() PRMetadata
        +Checks() []CheckRun
        +Commits() []CommitInfo
        +FilterByCommit(ctx, sha) ([]FileEntry, error)
    }
    class StageableSource {
        <<interface>>
        +StageFile(ctx, path) error
        +UnstageFile(ctx, path) error
        +StageAll(ctx) error
        +UnstageAll(ctx) error
        +Reload(ctx) error
        +ResolveAbsPath(relPath) string
    }

    DiffSource <|.. GitProvider
    StageableSource <|.. GitProvider
    DiffSource <|.. PRProvider
    ReviewableSource <|.. PRProvider
    OverviewSource <|.. PRProvider
```

### `internal/auth` — Authentication & Target Parsing
- **[auth.go](file:///home/dhanush/tools/github-viewer/internal/auth/auth.go)**:
  - Resolves tokens in priority order: `GH_TOKEN` → `GITHUB_TOKEN` → `gh auth token` (respecting `GH_HOST` for GitHub Enterprise).
  - Parses SSH (`git@github.com:owner/repo.git`), HTTPS, and `ssh://` remote URLs via `DetectRepoFromCwd()`.
  - Parses PR CLI arguments (`123`, `#123`, `owner/repo#123`, full URLs) via `ParsePRTarget()`.

### `internal/config` & `internal/theme` — Styling & Preferences
- **[config.go](file:///home/dhanush/tools/github-viewer/internal/config/config.go)**: Reads `~/.config/ghv/config.toml` with sensible VS Code defaults (`theme = "dark"`, `diff_mode = "split"`, `icons = "unicode"`, `tab_width = 4`, `sidebar_width = 30`).
- **[theme.go](file:///home/dhanush/tools/github-viewer/internal/theme/theme.go)**: Provides exact hex palettes for **VS Code Dark+**, **VS Code Light+**, and **High Contrast**, plus Unicode and optional Nerd Font file icons.

### `internal/diff` — High-Performance Virtualized Diff Engine
The diff engine is designed so rendering a 50-line terminal viewport across a **10,000-line file** takes **`0.89 ms/frame`** (well under the 8 ms / 120 fps budget):

```mermaid
flowchart LR
    Raw["Raw Unified Patch"] --> Parse["parser.go<br/>ParseUnifiedDiff()"]
    Parse --> Align["align.go + worddiff.go<br/>AlignHunk() + ComputeIntraLineSpans()"]
    Align --> Virt["virtual.go<br/>BuildVirtualDocument()<br/>Flat []VirtualRow"]
    Threads["[]ReviewThread"] --> Virt
    Virt --> Ruler["ruler.go<br/>ComputeOverviewRuler()"]
    Virt --> Slice["Viewport Slice<br/>Rows[scrollY : scrollY+H]"]
    Slice --> HL["highlight.go<br/>Highlighter.RenderLine()<br/>• Per-ext Lexer Cache<br/>• 4,096-line LRU Token Cache<br/>• Direct ANSI RGB Output"]
```

- **[parser.go](file:///home/dhanush/tools/github-viewer/internal/diff/parser.go)**: Parses `diff --git` headers, renames, binary markers, new/deleted modes, and `@@ -a,b +c,d @@` hunks with exact old/new line numbers.
- **[align.go](file:///home/dhanush/tools/github-viewer/internal/diff/align.go)**: Pairs contiguous removal/addition blocks row-by-row for Side-by-Side view, inserting `LineFiller` (diagonal-hatch `╱╱╱`) spacers when block lengths differ, and supporting whitespace-ignoring comparison.
- **[worddiff.go](file:///home/dhanush/tools/github-viewer/internal/diff/worddiff.go)**: Computes exact byte ranges (`[]HighlightSpan`) for changed tokens inside paired lines (skipping minified lines >2,000 chars to stay fast).
- **[highlight.go](file:///home/dhanush/tools/github-viewer/internal/diff/highlight.go)**: Combines syntax foreground colors with diff line backgrounds, intra-line highlight backgrounds, and search-match backgrounds. Uses cached lexers, a bounded LRU token cache, and direct truecolor ANSI sequences (`\x1b[38;2;R;G;Bm`) instead of per-token `lipgloss.Style` allocations (yielding a **45× speedup**).
- **[virtual.go](file:///home/dhanush/tools/github-viewer/internal/diff/virtual.go)**: Flattens unchanged-region bars (`⇕ N unchanged lines`), code rows, and inline review thread cards into a single `[]VirtualRow` slice with precomputed `ChangeRowIdx` for O(1) `F7` / `Shift+F7` change jumping.
- **[ruler.go](file:///home/dhanush/tools/github-viewer/internal/diff/ruler.go)**: Maps all document rows into terminal scrollbar buckets (`RulerAdded`, `RulerRemoved`, `RulerModified`, `RulerComment`) and converts mouse clicks back to `scrollY`.

### `internal/git` — Local Source Control Provider
- **[provider.go](file:///home/dhanush/tools/github-viewer/internal/git/provider.go)**:
  - In default working-tree mode, runs `git diff --cached`, `git diff`, and `git ls-files --others --exclude-standard` to populate **Staged Changes** and **Changes** (unstaged + untracked `U` with synthetic patches) simultaneously.
  - Implements `StageableSource` (`git add`, `git reset HEAD`, `git add -A`, `git reset HEAD`, live `Reload()`) and context expansion via `git show <ref>:<path>`.

### `internal/github` — GitHub GraphQL & REST Provider
- **[client.go](file:///home/dhanush/tools/github-viewer/internal/github/client.go)**: Pure `net/http` client with `Bearer` auth and 30s timeout. Categorizes repository PRs into VS Code's exact PR Explorer groups (`Waiting For My Review`, `Assigned To Me`, `Created By Me`, `All Open`).
- **[provider.go](file:///home/dhanush/tools/github-viewer/internal/github/provider.go)**:
  - Fires the PR GraphQL detail query and REST unified diff fetch **concurrently** via goroutines for fast PR startup.
  - Implements all review mutations: `markFileAsViewed` / `unmarkFileAsViewed`, `addPullRequestReview` (pending review batching & direct submission), `addPullRequestReviewThread` (single-line & multi-line range), `addPullRequestReviewThreadReply`, `resolveReviewThread` / `unresolveReviewThread`, and `FilterByCommit()`.

### `internal/ui/*` — VS Code Workbench UI Layer

```text
┌────┬──────────────────────────┬──────────────────────────────────────────────────────┬──┐
│ ☰  │ SOURCE CONTROL      ⊞ ⊟  │ token.go (Index) × │ token.go (Working Tree) ×       │  │
│ ⎇  │ 1 staged • 2 unstaged    ├──────────────────────────────────────────────────────┤  │
│ ⌕  │ ▾ STAGED CHANGES (1)     │ repo › internal › auth › token.go  [◫][↑][↓][✎][-]   │  │
│ ✓  │   ▪ token.go    M +18-6  ├──────────────────────────┬───────────────────────────┤▐ │
│ ⚙  │ ▾ CHANGES (2)            │  40   func Refresh() {   │  40   func Refresh() {    │  │
│    │   ▪ token.go    M +4-2   │  41 -   t := cache.Get() │+ 41 +   t := cache.Lock() │▐ │
│    │   ▪ new.go      U +12-0  │  42   ╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱╱ │  42 +   defer unlock()    │▐ │
├────┴──────────────────────────┴──────────────────────────────────────────────────────┴──┤
│ ⎇ main   • Staged token.go                  Ln 41, Col 1   Spaces: 4   Go   Split  Dark+│
└─────────────────────────────────────────────────────────────────────────────────────────┘
```

- **[workbench/workbench.go](file:///home/dhanush/tools/github-viewer/internal/ui/workbench/workbench.go)**: Root Bubble Tea model managing:
  - **Multi-Tab Editor**: Single-click opens/reuses an italicized **Preview Tab**; double-click/Enter/commenting pins it. Differentiates `file.go (Index)` vs `file.go (Working Tree)`.
  - **Mouse Ergonomics**: Hover-to-scroll on any pane, draggable sidebar & split-diff sashes, Overview Ruler click/drag, hover `[+]` gutter tracking, and click-and-drag multi-line range comments.
  - **Async Event Bus**: Dispatches non-blocking `tea.Cmd` goroutines for GitHub & Git operations and updates the Status Bar toast.
- **[activitybar/activitybar.go](file:///home/dhanush/tools/github-viewer/internal/ui/activitybar/activitybar.go)**: Far-left 4-column strip switching between `Changes`, `Pull Requests`, `Search Diff`, `Checks`, and `Settings`.
- **[sidebar/tree.go](file:///home/dhanush/tools/github-viewer/internal/ui/sidebar/tree.go)** & **[sidebar/panels.go](file:///home/dhanush/tools/github-viewer/internal/ui/sidebar/panels.go)**: Compact folder tree (`internal/ui/sidebar`), `STAGED CHANGES` / `CHANGES` collapsible sections, `Description` entry, `Reviewed X/Y` progress bar, Viewed `[✓]` checkboxes, PR Explorer, Cross-Diff Search (`Ctrl+Shift+F`), Checks, and Settings.
- **[diffeditor/editor.go](file:///home/dhanush/tools/github-viewer/internal/ui/diffeditor/editor.go)**: Virtualized Split/Unified diff viewport, Breadcrumbs + clickable toolbar, diagonal-hatch fillers, hover `[+]` gutter, inline review thread cards & composer, expandable unchanged regions, Overview Ruler, and floating top-right Find widget (`Ctrl+F`).
- **[codeeditor/editor.go](file:///home/dhanush/tools/github-viewer/internal/ui/codeeditor/editor.go)**: Built-in in-terminal code editor (`e` / `Ctrl+E` / `[✎ Edit]`) with live syntax highlighting, block cursor, auto-indent, undo (`Ctrl+Z`), mouse click-to-cursor, `Ctrl+S` save to disk, and automatic diff reload on `Esc`.
- **[description/description.go](file:///home/dhanush/tools/github-viewer/internal/ui/description/description.go)**: `glamour`-rendered Markdown PR Description tab with state badges, labels, reviewers, and CI checks.
- **[overlays/overlays.go](file:///home/dhanush/tools/github-viewer/internal/ui/overlays/overlays.go)**: Unified VS Code Quick Input (`Ctrl+P` for fuzzy file open, `>` or `F1` for Command Palette), Finish Review modal (`Ctrl+R`), and Help modal (`?`).

---

## 5. Runtime Data Flows

### Async Interaction Sequence (Example: Opening a PR & Submitting an Inline Review)

```mermaid
sequenceDiagram
    participant U as Terminal User
    participant WB as workbench.Model
    participant GH as github.PRProvider
    participant DE as diffeditor.Model

    U->>WB: Click PR #42 in PR Explorer
    WB->>GH: tea.Cmd -> LoadPR(owner, repo, 42)
    par Concurrent Fetch
        GH->>GH: GraphQL pullRequest(number: 42)
        GH->>GH: REST GET /pulls/42 (v3.diff)
    end
    GH-->>WB: prLoadedMsg{prov}
    WB->>DE: SetFile(firstFile, patch, threads)
    DE-->>U: Renders Split Diff + Inline Threads (< 1ms)

    U->>WB: Click blue [+] gutter on Line 41 & Ctrl+S
    WB->>GH: tea.Cmd -> AddComment(..., asReview: true)
    GH-->>WB: statusToastMsg("Added pending review comment")
    WB->>DE: UpdateThreads() -> Renders inline [PENDING] card
```

### Local Git Edit & Stage Flow

```mermaid
sequenceDiagram
    participant U as Terminal User
    participant WB as workbench.Model
    participant CE as codeeditor.Model
    participant Git as git.Provider

    U->>WB: Press 'e' or click [✎ Edit] on Line 41
    WB->>CE: LoadFile(absPath, line: 41)
    CE-->>U: Built-in syntax-highlighted editor at Line 41
    U->>CE: Edit code & press Ctrl+S
    CE->>CE: os.WriteFile(absPath)
    WB->>Git: tea.Cmd -> Reload()
    Git-->>WB: gitReloadedMsg("Saved file")
    U->>WB: Press Esc (Back to Diff) & press 's' (Stage)
    WB->>Git: tea.Cmd -> StageFile() -> git add + Reload()
    Git-->>WB: File moves from CHANGES -> STAGED CHANGES
```

---

## 6. Verification & Performance Summary

- **Automated Test Suite**: `go test -race ./...` covers `internal/auth`, `internal/diff`, `internal/git`, `internal/github`, `internal/ui/codeeditor`, `internal/ui/sidebar`, and `internal/ui/workbench`.
- **Benchmark**: `go test -bench=. -benchmem ./internal/diff/...` measures **~0.89 ms/op** for rendering a 50-row split-diff viewport across a 10,000-line file.
- **Build & Install**: `make install` compiles a stripped (`-ldflags="-s -w"`) ~17 MB static binary directly to `$(go env GOBIN)/ghv`.
