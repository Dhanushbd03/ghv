package theme

import (
	"path/filepath"
	"strings"
)

// Palette defines all colors for an authentic VS Code workbench theme.
type Palette struct {
	Name        string
	ChromaStyle string
	GlamourStyle string

	// Workbench Chrome
	ActivityBarBG     string
	ActivityBarFG     string
	ActivityBarActive string
	ActivityBarBorder string

	SidebarBG        string
	SidebarFG        string
	SidebarHeaderFG  string
	SidebarSelectBG  string
	SidebarSelectFG  string
	SidebarHoverBG   string
	SidebarBorder    string

	TabBarBG       string
	TabActiveBG    string
	TabActiveFG    string
	TabInactiveBG  string
	TabInactiveFG  string
	TabAccentTop   string
	TabBorder      string

	BreadcrumbBG string
	BreadcrumbFG string

	EditorBG     string
	EditorFG     string
	GutterBG     string
	GutterFG     string
	GutterHover  string
	LineSelectBG string

	// Diff Colors (VS Code Dark+ / Light+)
	AddLineBG      string
	AddIntraBG     string
	AddSignFG      string
	DelLineBG      string
	DelIntraBG     string
	DelSignFG      string
	FillerBG       string
	FillerFG       string
	UnchangedBarBG string
	UnchangedBarFG string

	// Merge Conflict Highlighting (VS Code-style Current / Incoming / Base tints)
	ConflictCurrentHeaderBG  string
	ConflictCurrentBG        string
	ConflictIncomingHeaderBG string
	ConflictIncomingBG       string
	ConflictBaseHeaderBG     string
	ConflictBaseBG           string

	// Inline Review Comments
	CommentCardBG    string
	CommentBorder    string
	CommentAuthorFG  string
	CommentPendingBG string
	CommentResolveFG string

	// Search & Selection
	SearchMatchBG string
	AccentBlue    string
	AccentGreen   string
	AccentRed     string
	AccentAmber   string
	AccentPurple  string
	MutedFG       string

	// Status Bar (VS Code #007ACC blue in PR mode, #68217A purple in local diff mode)
	StatusBarPRBG    string
	StatusBarLocalBG string
	StatusBarFG      string

	// Overlays (Quick Input, Find Widget, Modals)
	OverlayBG     string
	OverlayBorder string
	OverlayItemBG string
}

// DarkPlus returns the iconic VS Code Dark+ palette.
func DarkPlus() Palette {
	return Palette{
		Name:         "Dark+",
		ChromaStyle:  "onedark",
		GlamourStyle: "dark",

		ActivityBarBG:     "#333333",
		ActivityBarFG:     "#858585",
		ActivityBarActive: "#ffffff",
		ActivityBarBorder: "#252526",

		SidebarBG:       "#252526",
		SidebarFG:       "#cccccc",
		SidebarHeaderFG: "#bbbbbb",
		SidebarSelectBG: "#094771",
		SidebarSelectFG: "#ffffff",
		SidebarHoverBG:  "#2a2d2e",
		SidebarBorder:   "#3c3c3c",

		TabBarBG:      "#252526",
		TabActiveBG:   "#1e1e1e",
		TabActiveFG:   "#ffffff",
		TabInactiveBG: "#2d2d2d",
		TabInactiveFG: "#969696",
		TabAccentTop:  "#007acc",
		TabBorder:     "#252526",

		BreadcrumbBG: "#1e1e1e",
		BreadcrumbFG: "#a9a9a9",

		EditorBG:     "#1e1e1e",
		EditorFG:     "#d4d4d4",
		GutterBG:     "#1e1e1e",
		GutterFG:     "#858585",
		GutterHover:  "#007acc",
		LineSelectBG: "#264f78",

		AddLineBG:      "#1e3325",
		AddIntraBG:     "#2b5e38",
		AddSignFG:      "#4ec9b0",
		DelLineBG:      "#3b1d20",
		DelIntraBG:     "#6e2b30",
		DelSignFG:      "#f14c4c",
		FillerBG:       "#232323",
		FillerFG:       "#3b3b3b",
		UnchangedBarBG: "#252b33",
		UnchangedBarFG: "#8ab4f8",

		ConflictCurrentHeaderBG:  "#1f4f46",
		ConflictCurrentBG:        "#193632",
		ConflictIncomingHeaderBG: "#1f3f5c",
		ConflictIncomingBG:       "#1a2b3c",
		ConflictBaseHeaderBG:     "#4d3e1e",
		ConflictBaseBG:           "#332b18",

		CommentCardBG:    "#252526",
		CommentBorder:    "#007acc",
		CommentAuthorFG:  "#4fc1ff",
		CommentPendingBG: "#4d3800",
		CommentResolveFG: "#89d185",

		SearchMatchBG: "#515c6a",
		AccentBlue:    "#007acc",
		AccentGreen:   "#89d185",
		AccentRed:     "#f14c4c",
		AccentAmber:   "#cca700",
		AccentPurple:  "#c586c0",
		MutedFG:       "#858585",

		StatusBarPRBG:    "#007acc",
		StatusBarLocalBG: "#68217a",
		StatusBarFG:      "#ffffff",

		OverlayBG:     "#252526",
		OverlayBorder: "#454545",
		OverlayItemBG: "#04395e",
	}
}

// LightPlus returns the VS Code Light+ palette.
func LightPlus() Palette {
	return Palette{
		Name:         "Light+",
		ChromaStyle:  "vs",
		GlamourStyle: "light",

		ActivityBarBG:     "#2c2c2c",
		ActivityBarFG:     "#9d9d9d",
		ActivityBarActive: "#ffffff",
		ActivityBarBorder: "#e5e5e5",

		SidebarBG:       "#f3f3f3",
		SidebarFG:       "#333333",
		SidebarHeaderFG: "#616161",
		SidebarSelectBG: "#0060c0",
		SidebarSelectFG: "#ffffff",
		SidebarHoverBG:  "#e8e8e8",
		SidebarBorder:   "#d4d4d4",

		TabBarBG:      "#f3f3f3",
		TabActiveBG:   "#ffffff",
		TabActiveFG:   "#333333",
		TabInactiveBG: "#ececec",
		TabInactiveFG: "#6b6b6b",
		TabAccentTop:  "#007acc",
		TabBorder:     "#e5e5e5",

		BreadcrumbBG: "#ffffff",
		BreadcrumbFG: "#616161",

		EditorBG:     "#ffffff",
		EditorFG:     "#1e1e1e",
		GutterBG:     "#ffffff",
		GutterFG:     "#6e7681",
		GutterHover:  "#007acc",
		LineSelectBG: "#add6ff",

		AddLineBG:      "#e6ffec",
		AddIntraBG:     "#abf2bc",
		AddSignFG:      "#1a7f37",
		DelLineBG:      "#ffebe9",
		DelIntraBG:     "#ffcecb",
		DelSignFG:      "#cf222e",
		FillerBG:       "#f6f8fa",
		FillerFG:       "#d0d7de",
		UnchangedBarBG: "#eef4fb",
		UnchangedBarFG: "#0969da",

		ConflictCurrentHeaderBG:  "#bce3db",
		ConflictCurrentBG:        "#e4f5f1",
		ConflictIncomingHeaderBG: "#bfd9f2",
		ConflictIncomingBG:       "#e6f0fa",
		ConflictBaseHeaderBG:     "#f2e2b6",
		ConflictBaseBG:           "#fbf5e3",

		CommentCardBG:    "#f6f8fa",
		CommentBorder:    "#0969da",
		CommentAuthorFG:  "#0550ae",
		CommentPendingBG: "#fff8c5",
		CommentResolveFG: "#1a7f37",

		SearchMatchBG: "#ffdf5d",
		AccentBlue:    "#007acc",
		AccentGreen:   "#1a7f37",
		AccentRed:     "#cf222e",
		AccentAmber:   "#9a6700",
		AccentPurple:  "#8250df",
		MutedFG:       "#6e7681",

		StatusBarPRBG:    "#007acc",
		StatusBarLocalBG: "#68217a",
		StatusBarFG:      "#ffffff",

		OverlayBG:     "#f3f3f3",
		OverlayBorder: "#c8c8c8",
		OverlayItemBG: "#0060c0",
	}
}

// HighContrast returns the VS Code Dark High Contrast palette.
func HighContrast() Palette {
	p := DarkPlus()
	p.Name = "High Contrast"
	p.EditorBG = "#000000"
	p.SidebarBG = "#000000"
	p.ActivityBarBG = "#000000"
	p.TabActiveBG = "#000000"
	p.TabInactiveBG = "#111111"
	p.SidebarBorder = "#6fc3df"
	p.OverlayBorder = "#6fc3df"
	p.CommentBorder = "#f38518"
	return p
}

// ByName returns a palette by name ("dark", "light", "hc").
func ByName(name string) Palette {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "light", "light+":
		return LightPlus()
	case "hc", "high-contrast", "high contrast":
		return HighContrast()
	default:
		return DarkPlus()
	}
}

// NextTheme cycles Dark+ -> Light+ -> High Contrast -> Dark+.
func NextTheme(cur string) Palette {
	switch strings.ToLower(cur) {
	case "dark+":
		return LightPlus()
	case "light+":
		return HighContrast()
	default:
		return DarkPlus()
	}
}

// FileIcon returns a clean Unicode or Nerd Font icon for a file path.
func FileIcon(path string, nerd bool) string {
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.ToLower(filepath.Base(path))
	if nerd {
		switch {
		case base == "dockerfile":
			return "󰡨"
		case ext == ".go":
			return ""
		case ext == ".ts" || ext == ".tsx":
			return ""
		case ext == ".js" || ext == ".jsx":
			return ""
		case ext == ".py":
			return ""
		case ext == ".rs":
			return ""
		case ext == ".md":
			return ""
		case ext == ".json":
			return ""
		case ext == ".yaml" || ext == ".yml":
			return ""
		case ext == ".toml":
			return ""
		case ext == ".sh" || ext == ".bash":
			return ""
		case ext == ".css" || ext == ".scss":
			return ""
		case ext == ".html":
			return ""
		default:
			return ""
		}
	}
	// Clean universal Unicode icons that render crisply in every terminal.
	switch {
	case ext == ".md":
		return "▤"
	case ext == ".json" || ext == ".yaml" || ext == ".yml" || ext == ".toml":
		return "⚙"
	default:
		return "▪"
	}
}
