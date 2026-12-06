package branding

import (
	"context"
	"math"
	"strconv"
	"strings"

	"tradehall/core/settings"
)

type Preset struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Theme Theme  `json:"theme"`
}

// gray is a Tailwind neutral scale, from 50 to 950.
type gray [11]string

var (
	stone   = gray{"#fafaf9", "#f5f5f4", "#e7e5e4", "#d6d3d1", "#a8a29e", "#78716c", "#57534e", "#44403c", "#292524", "#1c1917", "#0c0a09"}
	zinc    = gray{"#fafafa", "#f4f4f5", "#e4e4e7", "#d4d4d8", "#a1a1aa", "#71717a", "#52525b", "#3f3f46", "#27272a", "#18181b", "#09090b"}
	slate   = gray{"#f8fafc", "#f1f5f9", "#e2e8f0", "#cbd5e1", "#94a3b8", "#64748b", "#475569", "#334155", "#1e293b", "#0f172a", "#020617"}
	neutral = gray{"#fafafa", "#f5f5f5", "#e5e5e5", "#d4d4d4", "#a3a3a3", "#737373", "#525252", "#404040", "#262626", "#171717", "#0a0a0a"}
)

// Presets are starting points for the theme editor. The first is the default.
func Presets() []Preset {
	return []Preset{
		preset("tradehall", "Tradehall", stone, "#b45309", "#f59e0b", true, 0.5, "instrument-sans"),
		preset("neutral", "Neutral", neutral, "#171717", "#e5e5e5", false, 0.625, "inter"),
		preset("ocean", "Ocean", slate, "#1d4ed8", "#60a5fa", true, 0.5, "plus-jakarta-sans"),
		preset("forest", "Forest", stone, "#15803d", "#4ade80", true, 0.5, "figtree"),
		preset("harbor", "Harbor", slate, "#0f766e", "#2dd4bf", false, 0.75, "dm-sans"),
		preset("rose", "Rose", zinc, "#be123c", "#fb7185", false, 0.75, "manrope"),
		preset("violet", "Violet", zinc, "#6d28d9", "#a78bfa", false, 0.625, "outfit"),
		preset("graphite", "Graphite", zinc, "#27272a", "#fafafa", true, 0.25, "ibm-plex-sans"),
	}
}

func PresetByKey(key string) (Theme, bool) {
	for _, p := range Presets() {
		if p.Key == key {
			return p.Theme.complete(), true
		}
	}

	return Theme{}, false
}

func preset(key, label string, g gray, primary, darkPrimary string, darkSidebar bool, radius float64, font string) Preset {
	light := map[string]string{
		"background": g[0], "foreground": g[9],
		"card": "#ffffff", "card-foreground": g[9],
		"popover": "#ffffff", "popover-foreground": g[9],
		"primary": primary, "primary-foreground": contrastingText(primary),
		"secondary": g[1], "secondary-foreground": g[8],
		"muted": g[1], "muted-foreground": g[6],
		"accent": g[1], "accent-foreground": g[8],
		"destructive": "#b91c1c", "destructive-foreground": "#ffffff",
		"success": "#15803d", "success-foreground": "#ffffff",
		"warning": "#b45309", "warning-foreground": "#ffffff",
		"info": "#0369a1", "info-foreground": "#ffffff",
		"border": g[2], "input": g[3], "ring": primary,
	}
	dark := map[string]string{
		"background": g[10], "foreground": g[0],
		"card": g[9], "card-foreground": g[0],
		"popover": g[9], "popover-foreground": g[0],
		"primary": darkPrimary, "primary-foreground": contrastingText(darkPrimary),
		"secondary": g[8], "secondary-foreground": g[0],
		"muted": g[8], "muted-foreground": g[4],
		"accent": g[8], "accent-foreground": g[0],
		"destructive": "#f87171", "destructive-foreground": g[9],
		"success": "#4ade80", "success-foreground": g[9],
		"warning": "#fbbf24", "warning-foreground": g[9],
		"info": "#38bdf8", "info-foreground": g[9],
		"border": g[8], "input": g[7], "ring": darkPrimary,
	}

	sidebar := func(m map[string]string, bg, fg, accent, border, primary string) {
		m["sidebar"], m["sidebar-foreground"] = bg, fg
		m["sidebar-primary"], m["sidebar-primary-foreground"] = primary, contrastingText(primary)
		m["sidebar-accent"], m["sidebar-accent-foreground"] = accent, fg
		m["sidebar-border"], m["sidebar-ring"] = border, primary
	}
	if darkSidebar {
		lightSidebarPrimary := primary
		if luminance(primary) < 0.08 {
			lightSidebarPrimary = darkPrimary
		}
		sidebar(light, g[9], g[2], g[7], g[8], lightSidebarPrimary)
	} else {
		sidebar(light, g[1], g[9], g[2], g[2], primary)
	}
	sidebar(dark, g[9], g[1], g[8], g[8], darkPrimary)

	return Preset{Key: key, Label: label, Theme: Theme{
		Preset: key, Light: light, Dark: dark, Radius: radius,
		FontSans: font, FontHeading: font, Appearance: "system",
	}}
}

// contrastingText is white when it meets 4.5:1 against the colour, otherwise near-black.
func contrastingText(hex string) string {
	if !strings.HasPrefix(hex, "#") {
		return "#ffffff"
	}
	if 1.05/(luminance(hex)+0.05) >= 4.5 {
		return "#ffffff"
	}

	return "#1c1917"
}

func luminance(hex string) float64 {
	value := strings.TrimPrefix(hex, "#")
	if len(value) == 3 {
		value = string([]byte{value[0], value[0], value[1], value[1], value[2], value[2]})
	}
	if len(value) < 6 {
		return 0
	}

	var channels [3]float64
	for i := range channels {
		n, err := strconv.ParseUint(value[i*2:i*2+2], 16, 8)
		if err != nil {
			return 0
		}
		c := float64(n) / 255
		if c <= 0.03928 {
			channels[i] = c / 12.92
		} else {
			channels[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}

	return 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2]
}

func getTheme(ctx context.Context) (Theme, bool, error) {
	return settings.Get[Theme](ctx, themeKey)
}

func putTheme(ctx context.Context, theme Theme) error {
	return settings.Put(ctx, themeKey, theme)
}

// ResetTheme forgets the saved theme and the old accent colour, back to the default preset.
func ResetTheme(ctx context.Context) error {
	if err := settings.Forget(ctx, themeKey); err != nil {
		return err
	}

	profile, err := CurrentProfile(ctx)
	if err != nil {
		return err
	}
	profile.Color = nil

	return Save(ctx, profile)
}
