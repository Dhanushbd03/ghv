package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dhanush/github-viewer/internal/auth"
	"github.com/dhanush/github-viewer/internal/config"
	"github.com/dhanush/github-viewer/internal/git"
	ghclient "github.com/dhanush/github-viewer/internal/github"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/ui/activitybar"
	"github.com/dhanush/github-viewer/internal/ui/workbench"
)

const version = "0.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "ghv: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg := config.Load()

	// Global quick flags before subcommand.
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		printUsage()
		return nil
	}
	if len(args) > 0 && (args[0] == "-v" || args[0] == "--version") {
		fmt.Printf("ghv %s\n", version)
		return nil
	}

	ctx := context.Background()
	cwd, _ := os.Getwd()
	repo, _ := auth.DetectRepoFromCwd(cwd)

	// Best-effort GitHub client (non-fatal for local `ghv diff` / `ghv show`).
	var client *ghclient.Client
	if creds, err := auth.Resolve(); err == nil {
		client = ghclient.NewClient(creds)
	}

	var src model.DiffSource
	initialView := activitybar.ViewChanges
	prState := "open"
	openDesc := false

	sub := ""
	subArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		subArgs = args[1:]
	}

	switch sub {
	case "diff":
		prov, err := git.NewDiffProvider(ctx, cwd, subArgs)
		if err != nil {
			return err
		}
		src = prov

	case "show":
		commit := "HEAD"
		if len(subArgs) > 0 {
			commit = subArgs[0]
		}
		prov, err := git.NewShowProvider(ctx, cwd, commit)
		if err != nil {
			return err
		}
		src = prov

	case "pr":
		if len(subArgs) == 0 {
			return fmt.Errorf("usage: ghv pr <number|owner/repo#number|url>")
		}
		if client == nil {
			if _, err := auth.Resolve(); err != nil {
				return err
			}
		}
		targetRepo, num, err := auth.ParsePRTarget(subArgs[0], repo)
		if err != nil {
			return err
		}
		repo = targetRepo
		prov, err := ghclient.LoadPR(ctx, client, repo.Owner, repo.Name, num)
		if err != nil {
			return err
		}
		src = prov
		openDesc = true

	case "prs":
		fs := flag.NewFlagSet("prs", flag.ContinueOnError)
		stateFlag := fs.String("state", "open", "PR state: open, closed, all")
		repoFlag := fs.String("repo", "", "Repository in owner/repo format")
		if err := fs.Parse(subArgs); err != nil {
			return err
		}
		prState = *stateFlag
		if *repoFlag != "" {
			parts := strings.SplitN(*repoFlag, "/", 2)
			if len(parts) != 2 {
				return fmt.Errorf("invalid --repo %q (expected owner/repo)", *repoFlag)
			}
			repo = auth.RepoRef{Owner: parts[0], Name: parts[1], Host: "github.com"}
		}
		if client == nil {
			if _, err := auth.Resolve(); err != nil {
				return err
			}
		}
		if repo.Owner == "" || repo.Name == "" {
			return fmt.Errorf("could not detect repository from git remote; pass --repo owner/repo")
		}
		initialView = activitybar.ViewPRs

	default:
		// Bare `ghv`: auto-detect open PR for current branch, else open local working-tree diff!
		branch := git.CurrentBranch(cwd)
		if client != nil && repo.Owner != "" && repo.Name != "" && branch != "" {
			if num, err := client.FindOpenPRForBranch(ctx, repo.Owner, repo.Name, branch); err == nil && num > 0 {
				if prov, err := ghclient.LoadPR(ctx, client, repo.Owner, repo.Name, num); err == nil {
					src = prov
					openDesc = true
				}
			}
		}
		if src == nil {
			prov, err := git.NewDiffProvider(ctx, cwd, args)
			if err != nil {
				// If not in a git repo or no local diff, fall back to PR Explorer if repo detected.
				if client != nil && repo.Owner != "" {
					initialView = activitybar.ViewPRs
				} else {
					return err
				}
			} else {
				src = prov
			}
		}
	}

	wb := workbench.New(workbench.Options{
		Config:          cfg,
		Source:          src,
		GitHubClient:    client,
		Repo:            repo,
		InitialView:     initialView,
		InitialPRState:  prState,
		OpenDescription: openDesc,
	})

	prog := tea.NewProgram(
		wb,
		tea.WithAltScreen(),
		tea.WithMouseAllMotion(),
	)
	_, err := prog.Run()
	return err
}

func printUsage() {
	fmt.Print(`ghv — VS Code-Grade Terminal GitHub PR & Git Diff Viewer

Usage:
  ghv                                 Auto-open current branch's GitHub PR, or local git diff
  ghv pr <number|owner/repo#num|url>  Open a specific GitHub Pull Request
  ghv prs [--state open|closed|all] [--repo owner/repo]
                                      Browse repository Pull Requests in the VS Code PR Explorer
  ghv diff [git-diff-args...]         Inspect local git diff (e.g. --staged, main..HEAD)
  ghv show [commit]                   Inspect a specific local git commit (default HEAD)

VS Code Shortcuts:
  Ctrl+P              Quick Open file (type '>' for Command Palette)
  F1 / Ctrl+Shift+P   Command Palette
  Ctrl+B              Toggle Primary Side Bar (drag sash border to resize)
  Ctrl+F              Floating Find widget inside diff
  Ctrl+Shift+F        Search across all changed files
  F7 / Shift+F7       Next / Previous change hunk (also Alt+Down / Alt+Up)
  Alt+V               Toggle Side-by-Side (Split) ↔ Inline (Unified)
  Enter / Click [+]   Add inline PR comment (drag gutter for multi-line range)
  Ctrl+R              Finish & Submit PR Review (Approve / Request Changes)
  ?                   Show full keybinding & mouse gesture reference
  Ctrl+Q              Quit
`)
}
