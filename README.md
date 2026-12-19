# ghv — VS Code-Grade Terminal GitHub PR & Git Diff Viewer

A fast, lightweight, single-binary terminal diff viewer built in Go + Bubble Tea that replicates the **VS Code workbench and GitHub Pull Requests extension** experience.

## Install

```bash
make install
# or:
go install -ldflags="-s -w" ./cmd/ghv
```

## Usage

```bash
ghv                                  # Auto-open current branch's GitHub PR, or local git diff
ghv pr 123                           # Open PR #123 in current repo
ghv pr owner/repo#123                # Open PR in any repo
ghv pr https://github.com/o/r/pull/1 # Open PR by URL
ghv prs [--state open|closed|all]    # Browse PRs in the VS Code PR Explorer
ghv diff [git-diff-args...]          # Local git diff (e.g. --staged, main..HEAD)
ghv show [commit]                    # Inspect a local git commit (default HEAD)
```

## Authentication

Zero setup if you already use the GitHub CLI (`gh auth login`). `ghv` resolves tokens automatically in this order:
1. `GH_TOKEN` / `GITHUB_TOKEN` environment variables
2. `gh auth token` (respects `GH_HOST` for GitHub Enterprise)

## VS Code Shortcuts & Mouse Ergonomics

| Action | Shortcut | Mouse |
|---|---|---|
| Quick Open changed file | `Ctrl+P` | Click file in sidebar (single = Preview tab, double = Pin) |
| Command Palette | `F1` / `Ctrl+Shift+P` / `>` in `Ctrl+P` | — |
| Toggle Primary Side Bar | `Ctrl+B` | Click Activity Bar icon / drag sash border to resize |
| Find in Diff | `Ctrl+F` | — |
| Search Across All Diffs | `Ctrl+Shift+F` | Click `⌕` in Activity Bar |
| Next / Previous Change | `F7` / `Shift+F7` (`Alt+Down`/`Alt+Up`) | Click `[↑]` `[↓]` toolbar or Overview Ruler scrollbar |
| Toggle Split ↔ Inline | `Alt+V` | Click `[◫ Split]` toolbar or Status Bar |
| Add Inline PR Comment | `Enter` / `Alt+C` on line | Click blue `[+]` gutter (drag across lines for range) |
| Reply / Collapse / Resolve | `r` / `c` / `v` on thread | — |
| Toggle File Viewed `[✓]` | `Space` (sidebar) / `Alt+M` (diff) | Click `[✓]` checkbox |
| Finish / Submit PR Review | `Ctrl+R` | Click pending review badge in Status Bar |
| Close / Switch Tabs | `Ctrl+W` / `Ctrl+Tab` | Click tab or `×` |
| Help / Quit | `?` / `Ctrl+Q` | — |

## Optional Configuration (`~/.config/ghv/config.toml`)

```toml
theme = "dark"            # "dark" (Dark+), "light" (Light+), "hc" (High Contrast)
diff_mode = "split"       # "split" or "unified"
icons = "unicode"         # "unicode" or "nerd"
tab_width = 4
sidebar_width = 30
ignore_whitespace = false
```
