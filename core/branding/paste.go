package branding

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Pasted is a theme read from what someone copied out of ui.shadcn.com/themes, tweakcn, or a
// shadcn registry: the colours it set, and what it left out or Tradehall can't use.
type Pasted struct {
	Name  string            `json:"name"`
	Light map[string]string `json:"light"`
	Dark  map[string]string `json:"dark"`
	// Radius is in rem, nil when the paste didn't set one.
	Radius      *float64 `json:"radius"`
	FontSans    string   `json:"font_sans"`
	FontHeading string   `json:"font_heading"`
	// Found counts the colours read across both modes.
	Found int `json:"found"`
	// Derived are tokens the paste left out that were worked out from the ones it set, such as the
	// sidebar from the page colours in themes made before shadcn had a sidebar.
	Derived []string `json:"derived"`
	// Missing are tokens the paste left out and nothing could stand in for, so the current
	// theme's values stay. Success, warning, and info are always here, since shadcn has no such
	// colours.
	Missing []string `json:"missing"`
	// Skipped are variables in the paste Tradehall doesn't use, such as chart colours and shadows.
	Skipped []string `json:"skipped"`
}

var ErrNoTheme = errors.New("No theme colours found. Paste the CSS with its :root and .dark blocks, the theme's JSON, or its tweakcn link.")

// aliases are names older shadcn themes used for today's tokens.
var aliases = map[string]string{
	"sidebar-background": "sidebar",
}

// derivations fill a missing token from one the paste set, the way shadcn's own defaults relate them.
var derivations = [][2]string{
	{"card", "background"},
	{"card-foreground", "foreground"},
	{"popover", "card"},
	{"popover-foreground", "card-foreground"},
	{"destructive-foreground", "primary-foreground"},
	{"sidebar", "background"},
	{"sidebar-foreground", "foreground"},
	{"sidebar-primary", "primary"},
	{"sidebar-primary-foreground", "primary-foreground"},
	{"sidebar-accent", "accent"},
	{"sidebar-accent-foreground", "accent-foreground"},
	{"sidebar-border", "border"},
	{"sidebar-ring", "ring"},
}

var namedColors = map[string]string{
	"white":       "#ffffff",
	"black":       "#000000",
	"transparent": "#0000",
}

var (
	commentPattern = regexp.MustCompile(`(?s)/\*.*?\*/`)
	// blockPattern finds innermost rule blocks, so :root inside @layer base is found too.
	blockPattern       = regexp.MustCompile(`([^{};]*)\{([^{}]*)\}`)
	declarationPattern = regexp.MustCompile(`--([A-Za-z0-9_-]+)\s*:\s*([^;]+)`)
	// bareHSLPattern is shadcn's Tailwind 3 format, the hsl() channels without the hsl().
	bareHSLPattern = regexp.MustCompile(`^-?[\d.]+(deg)?\s+[\d.]+%\s+[\d.]+%(\s*/\s*[\d.]+%?)?$`)
	degPattern     = regexp.MustCompile(`([\d.])deg\b`)
)

// ParseTheme reads a theme from pasted CSS, or from shadcn registry or tweakcn JSON.
func ParseTheme(source string) (Pasted, error) {
	pasted := Pasted{Light: map[string]string{}, Dark: map[string]string{}, Derived: []string{}, Missing: []string{}, Skipped: []string{}}
	source = strings.TrimSpace(source)

	if strings.HasPrefix(source, "{") {
		if err := pasted.readJSON(source); err != nil {
			return pasted, err
		}
	} else {
		pasted.readCSS(source)
	}

	if pasted.Found == 0 {
		return pasted, ErrNoTheme
	}
	pasted.fillGaps()

	return pasted, nil
}

func (p *Pasted) readCSS(css string) {
	css = commentPattern.ReplaceAllString(css, "")
	for _, block := range blockPattern.FindAllStringSubmatch(css, -1) {
		selector := strings.ToLower(strings.Join(strings.Fields(block[1]), " "))
		mode := modeOf(selector)
		if mode == "" {
			continue
		}
		for _, declaration := range declarationPattern.FindAllStringSubmatch(block[2], -1) {
			p.set(mode, declaration[1], declaration[2])
		}
	}
}

// modeOf says which mode a selector styles: dark for .dark and its usual spellings, light for
// :root, html, and .light, and nothing for @theme and every other rule.
func modeOf(selector string) string {
	switch {
	case strings.HasPrefix(selector, "@"):
		return ""
	case strings.Contains(selector, ".dark"), strings.Contains(selector, "=dark"), strings.Contains(selector, `="dark"`), strings.Contains(selector, "='dark'"):
		return "dark"
	case strings.Contains(selector, ":root"), selector == "html", strings.Contains(selector, ".light"):
		return "light"
	}

	return ""
}

type registryItem struct {
	Name    string                       `json:"name"`
	CSSVars map[string]map[string]string `json:"cssVars"`
	// Styles is how tweakcn's own theme JSON nests the modes.
	Styles map[string]map[string]string `json:"styles"`
	Light  map[string]string            `json:"light"`
	Dark   map[string]string            `json:"dark"`
}

func (p *Pasted) readJSON(source string) error {
	var item registryItem
	if err := json.Unmarshal([]byte(source), &item); err != nil {
		return errors.New("That JSON couldn't be read. Copy the whole theme, from the first { to the last }.")
	}
	p.Name = item.Name

	vars := item.CSSVars
	if vars == nil {
		vars = item.Styles
	}
	if vars == nil {
		vars = map[string]map[string]string{"light": item.Light, "dark": item.Dark}
	}

	// theme holds what's shared by both modes, such as the radius and fonts.
	for _, name := range sortedKeys(vars["theme"]) {
		p.set("light", name, vars["theme"][name])
	}
	for _, mode := range []string{"light", "dark"} {
		for _, name := range sortedKeys(vars[mode]) {
			p.set(mode, name, vars[mode][name])
		}
	}

	return nil
}

func (p *Pasted) set(mode, name, raw string) {
	name = strings.ToLower(strings.TrimSpace(name))
	value := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "!important"))
	if canonical, ok := aliases[name]; ok {
		name = canonical
	}

	switch {
	case name == "radius":
		if rem, ok := remOf(value); ok {
			p.Radius = &rem
		} else {
			p.skip(name)
		}
	case name == "font-sans":
		if font, ok := fontNamed(value); ok {
			p.FontSans = font
		} else {
			p.skip(name + " (" + firstFamily(value) + ")")
		}
	case name == "font-heading", name == "font-display":
		if font, ok := fontNamed(value); ok {
			p.FontHeading = font
		}
	case IsToken(name):
		color, ok := normalizeColor(value)
		if !ok {
			p.skip(name)

			return
		}
		target := p.Light
		if mode == "dark" {
			target = p.Dark
		}
		if _, seen := target[name]; !seen {
			p.Found++
		}
		target[name] = color
	default:
		p.skip(name)
	}
}

func (p *Pasted) skip(name string) {
	if !slices.Contains(p.Skipped, name) {
		p.Skipped = append(p.Skipped, name)
	}
}

// fillGaps derives the tokens a paste commonly leaves out, gives dark mode the light colours when
// the paste had only one mode, and lists what's still missing.
func (p *Pasted) fillGaps() {
	if len(p.Dark) == 0 {
		for token, value := range p.Light {
			p.Dark[token] = value
		}
	}
	if len(p.Light) == 0 {
		for token, value := range p.Dark {
			p.Light[token] = value
		}
	}

	for _, rule := range derivations {
		token, from := rule[0], rule[1]
		derived := false
		for _, values := range []map[string]string{p.Light, p.Dark} {
			if _, ok := values[token]; ok {
				continue
			}
			if value, ok := values[from]; ok {
				values[token] = value
				derived = true
			}
		}
		if derived && !slices.Contains(p.Derived, token) {
			p.Derived = append(p.Derived, token)
		}
	}

	for _, token := range Tokens {
		_, light := p.Light[token]
		_, dark := p.Dark[token]
		if !light || !dark {
			p.Missing = append(p.Missing, token)
		}
	}

	if p.FontHeading == "" {
		p.FontHeading = p.FontSans
	}
}

// normalizeColor turns a pasted value into one IsColor accepts: bare HSL channels get their hsl(),
// named black and white become hex, and "deg" units are dropped.
func normalizeColor(value string) (string, bool) {
	lower := strings.ToLower(value)
	if hex, ok := namedColors[lower]; ok {
		return hex, true
	}
	if bareHSLPattern.MatchString(lower) {
		lower = "hsl(" + lower + ")"
	}
	lower = degPattern.ReplaceAllString(lower, "$1")

	return lower, IsColor(lower)
}

func remOf(value string) (float64, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	divisor := 1.0
	switch {
	case strings.HasSuffix(value, "px"):
		value, divisor = strings.TrimSuffix(value, "px"), 16
	case strings.HasSuffix(value, "rem"):
		value = strings.TrimSuffix(value, "rem")
	case strings.HasSuffix(value, "em"):
		value = strings.TrimSuffix(value, "em")
	}
	amount, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0, false
	}
	rem := amount / divisor

	return rem, rem >= 0 && rem <= 2
}

func firstFamily(value string) string {
	first, _, _ := strings.Cut(value, ",")

	return strings.Trim(strings.TrimSpace(first), `"'`)
}

// fontNamed finds the font among Fonts whose name leads the family list.
func fontNamed(value string) (string, bool) {
	name := strings.ToLower(firstFamily(value))
	for _, font := range Fonts {
		if strings.ToLower(font.Label) == name || font.Key == name {
			return font.Key, true
		}
	}
	switch name {
	case "ui-sans-serif", "system-ui", "sans-serif", "-apple-system":
		return "system", true
	case "ui-monospace", "monospace":
		return "mono", true
	}

	return "", false
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	return keys
}
