package branding

import (
	"context"
	"fmt"
	"html/template"
	"regexp"
	"strconv"
	"strings"
)

const themeKey = "branding.theme"

// Tokens are the shadcn/ui theme variables every page is styled with, plus success, warning, and
// info for status colours. Each one is set for light and dark mode.
var Tokens = []string{
	"background", "foreground",
	"card", "card-foreground",
	"popover", "popover-foreground",
	"primary", "primary-foreground",
	"secondary", "secondary-foreground",
	"muted", "muted-foreground",
	"accent", "accent-foreground",
	"destructive", "destructive-foreground",
	"success", "success-foreground",
	"warning", "warning-foreground",
	"info", "info-foreground",
	"border", "input", "ring",
	"sidebar", "sidebar-foreground",
	"sidebar-primary", "sidebar-primary-foreground",
	"sidebar-accent", "sidebar-accent-foreground",
	"sidebar-border", "sidebar-ring",
}

type Theme struct {
	Preset      string            `json:"preset"`
	Light       map[string]string `json:"light"`
	Dark        map[string]string `json:"dark"`
	Radius      float64           `json:"radius"`
	FontSans    string            `json:"font_sans"`
	FontHeading string            `json:"font_heading"`
	// Appearance is the mode a visitor sees until they pick their own: system, light, or dark.
	Appearance string `json:"appearance"`
}

type Font struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Family string `json:"family"`
	// Bunny is the family and weights on fonts.bunny.net, empty for fonts every device has.
	Bunny string `json:"bunny"`
}

var Fonts = []Font{
	{Key: "system", Label: "System", Family: "ui-sans-serif, system-ui, sans-serif"},
	{Key: "instrument-sans", Label: "Instrument Sans", Family: "'Instrument Sans', ui-sans-serif, system-ui, sans-serif", Bunny: "instrument-sans:400,500,600,700"},
	{Key: "inter", Label: "Inter", Family: "'Inter', ui-sans-serif, system-ui, sans-serif", Bunny: "inter:400,500,600,700"},
	{Key: "figtree", Label: "Figtree", Family: "'Figtree', ui-sans-serif, system-ui, sans-serif", Bunny: "figtree:400,500,600,700"},
	{Key: "dm-sans", Label: "DM Sans", Family: "'DM Sans', ui-sans-serif, system-ui, sans-serif", Bunny: "dm-sans:400,500,600,700"},
	{Key: "manrope", Label: "Manrope", Family: "'Manrope', ui-sans-serif, system-ui, sans-serif", Bunny: "manrope:400,500,600,700"},
	{Key: "plus-jakarta-sans", Label: "Plus Jakarta Sans", Family: "'Plus Jakarta Sans', ui-sans-serif, system-ui, sans-serif", Bunny: "plus-jakarta-sans:400,500,600,700"},
	{Key: "ibm-plex-sans", Label: "IBM Plex Sans", Family: "'IBM Plex Sans', ui-sans-serif, system-ui, sans-serif", Bunny: "ibm-plex-sans:400,500,600,700"},
	{Key: "source-sans-3", Label: "Source Sans 3", Family: "'Source Sans 3', ui-sans-serif, system-ui, sans-serif", Bunny: "source-sans-3:400,500,600,700"},
	{Key: "nunito-sans", Label: "Nunito Sans", Family: "'Nunito Sans', ui-sans-serif, system-ui, sans-serif", Bunny: "nunito-sans:400,500,600,700"},
	{Key: "outfit", Label: "Outfit", Family: "'Outfit', ui-sans-serif, system-ui, sans-serif", Bunny: "outfit:400,500,600,700"},
	{Key: "space-grotesk", Label: "Space Grotesk", Family: "'Space Grotesk', ui-sans-serif, system-ui, sans-serif", Bunny: "space-grotesk:400,500,600,700"},
	{Key: "instrument-serif", Label: "Instrument Serif", Family: "'Instrument Serif', ui-serif, Georgia, serif", Bunny: "instrument-serif:400,400i"},
	{Key: "lora", Label: "Lora", Family: "'Lora', ui-serif, Georgia, serif", Bunny: "lora:400,500,600,700"},
	{Key: "fraunces", Label: "Fraunces", Family: "'Fraunces', ui-serif, Georgia, serif", Bunny: "fraunces:400,500,600,700"},
	{Key: "merriweather", Label: "Merriweather", Family: "'Merriweather', ui-serif, Georgia, serif", Bunny: "merriweather:400,700"},
	{Key: "mono", Label: "Monospace", Family: "ui-monospace, SFMono-Regular, Menlo, monospace"},
}

func FontByKey(key string) (Font, bool) {
	for _, font := range Fonts {
		if font.Key == key {
			return font, true
		}
	}

	return Font{}, false
}

var Appearances = []string{"system", "light", "dark"}

// colorPattern accepts the colour syntaxes shadcn theme generators export. It allows no letters
// beyond the function name, so a value can't close the declaration or load a URL.
var colorPattern = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|(rgb|rgba|hsl|hsla|oklch|oklab|lab|lch)\(\s*[0-9.%+\-\s/,]+\))$`)

func IsColor(value string) bool {
	return colorPattern.MatchString(strings.TrimSpace(value))
}

func IsToken(name string) bool {
	for _, token := range Tokens {
		if token == name {
			return true
		}
	}

	return false
}

// CurrentTheme returns the saved theme with every token filled, starting from the default preset
// (tinted with the old single accent colour) when nothing is saved.
func CurrentTheme(ctx context.Context) (Theme, error) {
	theme, found, err := getTheme(ctx)
	if err != nil {
		return Theme{}, err
	}
	if found {
		return theme.complete(), nil
	}

	theme = DefaultTheme()
	profile, err := CurrentProfile(ctx)
	if err != nil {
		return Theme{}, err
	}
	if profile.Color != nil && IsColor(*profile.Color) {
		theme.Preset = "custom"
		for _, token := range []string{"primary", "ring", "sidebar-primary", "sidebar-ring"} {
			theme.Light[token] = *profile.Color
		}
		theme.Light["primary-foreground"] = contrastingText(*profile.Color)
		theme.Light["sidebar-primary-foreground"] = theme.Light["primary-foreground"]
	}

	return theme, nil
}

func SaveTheme(ctx context.Context, theme Theme) error {
	return putTheme(ctx, theme.complete())
}

func DefaultTheme() Theme {
	theme, _ := PresetByKey("tradehall")

	return theme
}

// complete fills missing tokens and settings from the default preset and drops anything unknown.
func (t Theme) complete() Theme {
	base := Presets()[0].Theme
	out := Theme{
		Preset:      t.Preset,
		Light:       map[string]string{},
		Dark:        map[string]string{},
		Radius:      t.Radius,
		FontSans:    t.FontSans,
		FontHeading: t.FontHeading,
		Appearance:  t.Appearance,
	}

	for _, token := range Tokens {
		out.Light[token] = pick(t.Light[token], base.Light[token])
		out.Dark[token] = pick(t.Dark[token], base.Dark[token])
	}
	if out.Radius < 0 || out.Radius > 2 {
		out.Radius = base.Radius
	}
	if _, ok := FontByKey(out.FontSans); !ok {
		out.FontSans = base.FontSans
	}
	if _, ok := FontByKey(out.FontHeading); !ok {
		out.FontHeading = out.FontSans
	}
	if !contains(Appearances, out.Appearance) {
		out.Appearance = "system"
	}

	return out
}

func pick(value, fallback string) string {
	if IsColor(value) {
		return strings.TrimSpace(value)
	}

	return fallback
}

// CSS is the theme as CSS variables. html:root outranks the :root defaults in app.css however
// the stylesheets end up ordered.
func (t Theme) CSS() template.CSS {
	var css strings.Builder

	sans, _ := FontByKey(t.FontSans)
	heading, _ := FontByKey(t.FontHeading)

	css.WriteString("html:root{")
	writeTokens(&css, t.Light)
	fmt.Fprintf(&css, "--radius:%srem;--theme-font-sans:%s;--theme-font-heading:%s;}", strconv.FormatFloat(t.Radius, 'f', -1, 64), sans.Family, heading.Family)
	css.WriteString("html:root.dark{")
	writeTokens(&css, t.Dark)
	css.WriteString("}")

	return template.CSS(css.String())
}

func writeTokens(css *strings.Builder, values map[string]string) {
	for _, token := range Tokens {
		if value, ok := values[token]; ok && IsColor(value) {
			fmt.Fprintf(css, "--%s:%s;", token, value)
		}
	}
}

// FontURL is the stylesheet that loads the theme's web fonts, empty when it uses only system fonts.
func (t Theme) FontURL() string {
	var families []string
	for _, key := range []string{t.FontSans, t.FontHeading} {
		font, ok := FontByKey(key)
		if ok && font.Bunny != "" && !contains(families, font.Bunny) {
			families = append(families, font.Bunny)
		}
	}
	if len(families) == 0 {
		return ""
	}

	return "https://fonts.bunny.net/css?family=" + strings.Join(families, "|") + "&display=swap"
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}

	return false
}
