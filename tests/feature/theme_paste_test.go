package feature_test

import (
	"encoding/json"
	"slices"
	"testing"

	"go.laravel.com/httpclienttest"

	"tradehall/core/branding"
	"tradehall/tests"
)

const shadcnCSS = `@import "tailwindcss";
/* Zinc, from ui.shadcn.com/themes */
@layer base {
  :root {
    --radius: 0.65rem;
    --background: oklch(1 0 0);
    --foreground: oklch(0.141 0.005 285.823);
    --primary: oklch(0.21 0.006 285.885);
    --primary-foreground: oklch(0.985 0 0);
    --accent: oklch(0.967 0.001 286.375);
    --border: oklch(0.92 0.004 286.32);
    --chart-1: oklch(0.646 0.222 41.116);
  }
  .dark {
    --background: oklch(0.141 0.005 285.823);
    --foreground: oklch(0.985 0 0);
    --primary: oklch(0.92 0.004 286.32) !important;
  }
}
@theme inline {
  --color-background: var(--background);
  --color-primary: var(--primary);
}`

func TestPastedShadcnCSSBecomesThemeVariables(t *testing.T) {
	pasted, err := branding.ParseTheme(shadcnCSS)
	if err != nil {
		t.Fatal(err)
	}

	if pasted.Light["primary"] != "oklch(0.21 0.006 285.885)" || pasted.Dark["primary"] != "oklch(0.92 0.004 286.32)" {
		t.Errorf("primary is %q light and %q dark", pasted.Light["primary"], pasted.Dark["primary"])
	}
	if pasted.Radius == nil || *pasted.Radius != 0.65 {
		t.Errorf("the radius is %v", pasted.Radius)
	}
	if pasted.Found != 9 {
		t.Errorf("found %d colours, want 9", pasted.Found)
	}
	if pasted.Light["sidebar"] != "oklch(1 0 0)" || !slices.Contains(pasted.Derived, "sidebar") {
		t.Errorf("the sidebar wasn't derived from the page: %q, derived %v", pasted.Light["sidebar"], pasted.Derived)
	}
	if !slices.Contains(pasted.Skipped, "chart-1") || slices.Contains(pasted.Skipped, "color-primary") {
		t.Errorf("skipped %v, want chart-1 and nothing from @theme", pasted.Skipped)
	}
	if !slices.Contains(pasted.Missing, "success") {
		t.Errorf("missing %v, want success kept from the current theme", pasted.Missing)
	}
}

func TestPastedTailwind3HSLGetsItsHSLFunction(t *testing.T) {
	pasted, err := branding.ParseTheme(`:root { --background: 0 0% 100%; --primary: 222.2deg 47.4% 11.2%; --sidebar-background: 0 0% 98%; --radius: 8px }
html.dark { --background: 222.2 84% 4.9%; --primary: white; }`)
	if err != nil {
		t.Fatal(err)
	}

	for got, want := range map[string]string{
		pasted.Light["background"]: "hsl(0 0% 100%)",
		pasted.Light["primary"]:    "hsl(222.2 47.4% 11.2%)",
		pasted.Light["sidebar"]:    "hsl(0 0% 98%)",
		pasted.Dark["background"]:  "hsl(222.2 84% 4.9%)",
		pasted.Dark["primary"]:     "#ffffff",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if pasted.Radius == nil || *pasted.Radius != 0.5 {
		t.Errorf("8px came out as %v rem", pasted.Radius)
	}
}

func tweakcnTheme() map[string]any {
	return map[string]any{
		"$schema": "https://ui.shadcn.com/schema/registry-item.json",
		"name":    "amber-minimal",
		"type":    "registry:style",
		"cssVars": map[string]any{
			"theme": map[string]string{"font-sans": "Inter, sans-serif", "font-mono": "JetBrains Mono, monospace", "radius": "0.375rem"},
			"light": map[string]string{"background": "oklch(1.0000 0 0)", "primary": "oklch(0.7686 0.1647 70.0804)", "shadow-sm": "0 1px 3px 0px hsl(0 0% 0% / 0.10)"},
			"dark":  map[string]string{"background": "oklch(0.2046 0 0)", "primary": "oklch(0.7686 0.1647 70.0804)"},
		},
	}
}

func TestPastedTweakcnJSONSetsFontsAndRadius(t *testing.T) {
	c := tests.New(t)

	res := c.ActingAs(tests.Owner(c)).PostJSON("/settings/branding/theme/import", map[string]any{"source": mustJSON(t, tweakcnTheme())}).AssertOK()
	res.AssertJSON(map[string]any{
		"name":         "amber-minimal",
		"font_sans":    "inter",
		"font_heading": "inter",
		"radius":       0.375,
		"found":        4,
		"light":        map[string]any{"primary": "oklch(0.7686 0.1647 70.0804)"},
	})
	res.AssertJSONFragment(map[string]any{"skipped": []any{"font-mono", "shadow-sm"}})
}

func TestATweakcnLinkIsFetchedFromItsRegistry(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	httpclienttest.New(c).PreventStrayRequests().
		Respond("https://tweakcn.com/r/themes/amber-minimal", httpclienttest.JSON(tweakcnTheme()))

	c.ActingAs(owner).PostJSON("/settings/branding/theme/import", map[string]any{"source": "https://tweakcn.com/themes/amber-minimal"}).
		AssertOK().AssertJSON(map[string]any{"name": "amber-minimal", "font_sans": "inter"})

	c.ActingAs(owner).PostJSON("/settings/branding/theme/import", map[string]any{"source": "https://169.254.169.254/latest/meta-data"}).
		AssertStatus(422)
}

func TestPastingSomethingThatIsNotAThemeSaysSo(t *testing.T) {
	c := tests.New(t)

	c.ActingAs(tests.Owner(c)).PostJSON("/settings/branding/theme/import", map[string]any{"source": "body { color: red; }"}).
		AssertStatus(422).AssertJSONFragment(map[string]any{"message": branding.ErrNoTheme.Error()})
	c.ActingAs(tests.StaffWith(c, "clients.view")).PostJSON("/settings/branding/theme/import", map[string]any{"source": shadcnCSS}).
		AssertForbidden()
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}
