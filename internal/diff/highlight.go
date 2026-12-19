package diff

import (
	"container/list"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// StyledToken is a single syntax-colored slice of text on a line.
type StyledToken struct {
	Text string
	FG   string // Hex foreground color, e.g. "#9cdcfe", or "" for default
	Bold bool
	Ital bool
}

// Highlighter tokenizes source lines using chroma/v2 with a bounded LRU cache
// and fast zero-overhead ANSI RGB rendering.
type Highlighter struct {
	mu         sync.Mutex
	maxEntries int
	styleName  string
	style      *chroma.Style
	cache      map[string]*list.Element
	lru        *list.List
	lexerCache map[string]chroma.Lexer
	fgANSI     map[string]string
	bgANSI     map[string]string
}

type cacheEntry struct {
	key    string
	tokens []StyledToken
}

// NewHighlighter creates a Highlighter with a bounded LRU cache (e.g., 4096 lines).
func NewHighlighter(styleName string, maxEntries int) *Highlighter {
	if maxEntries <= 0 {
		maxEntries = 4096
	}
	st := styles.Get(styleName)
	if st == nil {
		st = styles.Fallback
	}
	return &Highlighter{
		maxEntries: maxEntries,
		styleName:  styleName,
		style:      st,
		cache:      make(map[string]*list.Element, maxEntries),
		lru:        list.New(),
		lexerCache: make(map[string]chroma.Lexer, 32),
		fgANSI:     make(map[string]string, 64),
		bgANSI:     make(map[string]string, 32),
	}
}

// SetStyle switches the syntax highlighting theme.
func (h *Highlighter) SetStyle(styleName string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.styleName == styleName {
		return
	}
	st := styles.Get(styleName)
	if st == nil {
		st = styles.Fallback
	}
	h.styleName = styleName
	h.style = st
	h.cache = make(map[string]*list.Element, h.maxEntries)
	h.lru.Init()
}

func (h *Highlighter) getLexer(filename string) chroma.Lexer {
	ext := strings.ToLower(filepath.Ext(filename))
	key := ext
	if key == "" {
		key = strings.ToLower(filepath.Base(filename))
	}
	h.mu.Lock()
	if l, ok := h.lexerCache[key]; ok {
		h.mu.Unlock()
		return l
	}
	h.mu.Unlock()

	l := lexers.Match(filename)
	if l == nil {
		l = lexers.Fallback
	}
	l = chroma.Coalesce(l)

	h.mu.Lock()
	h.lexerCache[key] = l
	h.mu.Unlock()
	return l
}

func (h *Highlighter) fgSeq(hex string) string {
	if hex == "" {
		return ""
	}
	h.mu.Lock()
	if s, ok := h.fgANSI[hex]; ok {
		h.mu.Unlock()
		return s
	}
	h.mu.Unlock()

	seq := hexToANSI(hex, false)
	h.mu.Lock()
	h.fgANSI[hex] = seq
	h.mu.Unlock()
	return seq
}

func (h *Highlighter) bgSeq(hex string) string {
	if hex == "" {
		return ""
	}
	h.mu.Lock()
	if s, ok := h.bgANSI[hex]; ok {
		h.mu.Unlock()
		return s
	}
	h.mu.Unlock()

	seq := hexToANSI(hex, true)
	h.mu.Lock()
	h.bgANSI[hex] = seq
	h.mu.Unlock()
	return seq
}

func hexToANSI(hex string, isBG bool) string {
	s := strings.TrimPrefix(hex, "#")
	if len(s) != 6 {
		return ""
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return ""
	}
	if isBG {
		return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}

// TokenizeLine returns syntax-highlighted tokens for a single line of code.
func (h *Highlighter) TokenizeLine(filename, line string) []StyledToken {
	if line == "" {
		return nil
	}
	key := filename + "\x00" + line

	h.mu.Lock()
	if elem, ok := h.cache[key]; ok {
		h.lru.MoveToFront(elem)
		toks := elem.Value.(*cacheEntry).tokens
		h.mu.Unlock()
		return toks
	}
	st := h.style
	h.mu.Unlock()

	lexer := h.getLexer(filename)
	iter, err := lexer.Tokenise(nil, line)
	if err != nil {
		return []StyledToken{{Text: line}}
	}

	tokens := make([]StyledToken, 0, 12)
	for tok := iter(); tok != chroma.EOF; tok = iter() {
		val := strings.TrimRight(tok.Value, "\r\n")
		if val == "" {
			continue
		}
		entry := st.Get(tok.Type)
		fg := ""
		if entry.Colour.IsSet() {
			fg = entry.Colour.String()
		}
		tokens = append(tokens, StyledToken{
			Text: val,
			FG:   fg,
			Bold: entry.Bold == chroma.Yes,
			Ital: entry.Italic == chroma.Yes,
		})
	}

	h.mu.Lock()
	if _, exists := h.cache[key]; !exists {
		elem := h.lru.PushFront(&cacheEntry{key: key, tokens: tokens})
		h.cache[key] = elem
		if h.lru.Len() > h.maxEntries {
			oldest := h.lru.Back()
			if oldest != nil {
				h.lru.Remove(oldest)
				delete(h.cache, oldest.Value.(*cacheEntry).key)
			}
		}
	}
	h.mu.Unlock()

	return tokens
}

// RenderLine renders a single line of code with syntax foreground, base diff background,
// intra-line highlight spans, optional search match spans, horizontal scroll offset,
// tab expansion, and exact width padding.
func (h *Highlighter) RenderLine(
	filename string,
	rawLine string,
	tabWidth int,
	hScroll int,
	width int,
	baseBG string,
	intraBG string,
	intraSpans []HighlightSpan,
	searchBG string,
	searchSpans []HighlightSpan,
	defaultFG string,
) string {
	if width <= 0 {
		return ""
	}
	if tabWidth <= 0 {
		tabWidth = 4
	}

	expanded, origToExp := expandTabsWithMap(rawLine, tabWidth)
	tokens := h.TokenizeLine(filename, expanded)
	if len(tokens) == 0 && expanded != "" {
		tokens = []StyledToken{{Text: expanded, FG: defaultFG}}
	}

	n := len(expanded)
	var intraMask []bool
	if len(intraSpans) > 0 {
		intraMask = make([]bool, n)
		for _, sp := range intraSpans {
			s := mapOffset(origToExp, sp.Start, n)
			e := mapOffset(origToExp, sp.End, n)
			for i := s; i < e && i < n; i++ {
				intraMask[i] = true
			}
		}
	}
	var searchMask []bool
	if len(searchSpans) > 0 {
		searchMask = make([]bool, n)
		for _, sp := range searchSpans {
			s := mapOffset(origToExp, sp.Start, n)
			e := mapOffset(origToExp, sp.End, n)
			for i := s; i < e && i < n; i++ {
				searchMask[i] = true
			}
		}
	}

	baseBGSeq := h.bgSeq(baseBG)
	intraBGSeq := h.bgSeq(intraBG)
	searchBGSeq := h.bgSeq(searchBG)
	defFGSeq := h.fgSeq(defaultFG)

	var sb strings.Builder
	sb.Grow(width * 2)

	col := 0
	byteIdx := 0
	renderedCols := 0

	writeRun := func(text, fgHex, bgSeq string, bold, ital bool) {
		if text == "" {
			return
		}
		if bold {
			sb.WriteString("\x1b[1m")
		}
		if ital {
			sb.WriteString("\x1b[3m")
		}
		if fgHex != "" {
			sb.WriteString(h.fgSeq(fgHex))
		} else if defFGSeq != "" {
			sb.WriteString(defFGSeq)
		}
		if bgSeq != "" {
			sb.WriteString(bgSeq)
		}
		sb.WriteString(text)
		sb.WriteString("\x1b[0m")
	}

	for _, tok := range tokens {
		var runBuf strings.Builder
		curBGSeq := ""
		runStarted := false

		for _, r := range tok.Text {
			rLen := len(string(r))
			rw := runeWidth(r)

			bgSeq := baseBGSeq
			if byteIdx < n {
				if searchMask != nil && searchMask[byteIdx] && searchBGSeq != "" {
					bgSeq = searchBGSeq
				} else if intraMask != nil && intraMask[byteIdx] && intraBGSeq != "" {
					bgSeq = intraBGSeq
				}
			}

			if col+rw > hScroll && renderedCols < width {
				if renderedCols+rw <= width {
					if runStarted && bgSeq != curBGSeq {
						writeRun(runBuf.String(), tok.FG, curBGSeq, tok.Bold, tok.Ital)
						runBuf.Reset()
					}
					curBGSeq = bgSeq
					runStarted = true
					runBuf.WriteRune(r)
					renderedCols += rw
				}
			}

			col += rw
			byteIdx += rLen
			if renderedCols >= width {
				break
			}
		}
		if runBuf.Len() > 0 {
			writeRun(runBuf.String(), tok.FG, curBGSeq, tok.Bold, tok.Ital)
		}
		if renderedCols >= width {
			break
		}
	}

	if renderedCols < width {
		if baseBGSeq != "" {
			sb.WriteString(baseBGSeq)
		}
		for i := renderedCols; i < width; i++ {
			sb.WriteByte(' ')
		}
		sb.WriteString("\x1b[0m")
	}

	return sb.String()
}

func expandTabsWithMap(s string, tabWidth int) (string, []int) {
	if !strings.ContainsRune(s, '\t') {
		return s, nil
	}
	var sb strings.Builder
	sb.Grow(len(s) + 16)
	origToExp := make([]int, len(s)+1)
	col := 0
	for i := 0; i < len(s); i++ {
		origToExp[i] = sb.Len()
		if s[i] == '\t' {
			spaces := tabWidth - (col % tabWidth)
			for k := 0; k < spaces; k++ {
				sb.WriteByte(' ')
			}
			col += spaces
		} else {
			sb.WriteByte(s[i])
			col++
		}
	}
	origToExp[len(s)] = sb.Len()
	return sb.String(), origToExp
}

func mapOffset(m []int, idx int, maxVal int) int {
	if m == nil {
		if idx < 0 {
			return 0
		}
		if idx > maxVal {
			return maxVal
		}
		return idx
	}
	if idx < 0 {
		return 0
	}
	if idx >= len(m) {
		return maxVal
	}
	return m[idx]
}

func runeWidth(r rune) int {
	if r < 0x7f {
		return 1
	}
	if (r >= 0x1100 && r <= 0x115F) || (r >= 0x2E80 && r <= 0x9FFF) || (r >= 0xAC00 && r <= 0xD7A3) || (r >= 0xF900 && r <= 0xFAFF) || (r >= 0x1F300 && r <= 0x1FAFF) {
		return 2
	}
	return 1
}

// LanguageForFile returns a human-readable language label for the VS Code Status Bar.
func LanguageForFile(filename string) string {
	lexer := lexers.Match(filename)
	if lexer == nil {
		return "Plain Text"
	}
	cfg := lexer.Config()
	if cfg == nil || cfg.Name == "" {
		return "Plain Text"
	}
	return cfg.Name
}
