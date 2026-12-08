package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"

	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/mails"
	"tradehall/tests"
)

func theme(primary string) map[string]any {
	return map[string]any{
		"preset":       "custom",
		"light":        map[string]string{"primary": primary, "background": "oklch(0.98 0.01 90)"},
		"dark":         map[string]string{"primary": "#fbbf24"},
		"radius":       0.75,
		"font_sans":    "inter",
		"font_heading": "fraunces",
		"appearance":   "dark",
	}
}

func TestASavedThemeStylesEveryPage(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).Get("/settings/branding/theme").AssertOK().AssertInertia("Settings/Theme")
	c.ActingAs(owner).PutJSON("/settings/branding/theme", theme("#0f766e")).AssertRedirect("/settings/branding/theme")

	page := c.NewBrowser().Get("/login").AssertOK()
	for _, want := range []string{
		"--primary:#0f766e;", "--background:oklch(0.98 0.01 90);", "--radius:0.75rem;",
		"html:root.dark{", "--primary:#fbbf24;", "fonts.bunny.net/css?family=inter:400,500,600,700%7cfraunces",
	} {
		if !strings.Contains(page.Body, want) {
			t.Errorf("the login page is missing %q", want)
		}
	}

	brand, err := branding.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if brand.Color != "#0f766e" {
		t.Errorf("the brand colour is %q, want the theme's primary", brand.Color)
	}

	c.ActingAs(owner).Delete("/settings/branding/theme").AssertRedirect("/settings/branding/theme")
	if !strings.Contains(c.NewBrowser().Get("/login").Body, "--primary:#b45309;") {
		t.Error("resetting didn't go back to the default theme")
	}
}

func TestAThemeOnlyAcceptsKnownTokensAndColours(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).PutJSON("/settings/branding/theme", theme("red;}body{background:url(x)")).AssertInvalid("light")

	unknown := theme("#000000")
	unknown["light"] = map[string]string{"font-family": "#000000"}
	c.ActingAs(owner).PutJSON("/settings/branding/theme", unknown).AssertInvalid("light")

	badFont := theme("#000000")
	badFont["font_sans"] = "Comic Sans"
	c.ActingAs(owner).PutJSON("/settings/branding/theme", badFont).AssertInvalid("font_sans")
}

func TestCustomCodeNeedsItsOwnPermission(t *testing.T) {
	c := tests.New(t)
	designer := tests.StaffWith(c, access.Branding)

	c.ActingAs(designer).Get("/settings/branding/theme").AssertOK()
	c.ActingAs(designer).Get("/settings/branding/code").AssertForbidden()
	c.ActingAs(designer).Put("/settings/branding/code", url.Values{"head": {"<script>steal()</script>"}}).AssertForbidden()

	coder := tests.StaffWith(c, access.BrandingCode)
	c.ActingAs(coder).Get("/settings/branding/code").AssertOK().AssertInertia("Settings/CustomCode")
}

func TestCustomCodeLoadsOnClientPagesAndNotOnStaffPagesUnlessAsked(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	contact := tests.ContactOf(c, tests.Client(c))

	c.ActingAs(owner).Put("/settings/branding/code", url.Values{
		"css":           {".x{color:red}"},
		"head":          {`<script src="https://chat.example/widget.js"></script>`},
		"body_end":      {"<script>window.bodyEnd = true</script>"},
		"portal_header": {"<p>Closed Dec 25</p>"},
	}).AssertRedirect("/settings/branding/code")

	for name, res := range map[string]*webtest.Response{
		"login":  c.NewBrowser().Get("/login"),
		"portal": c.ActingAs(contact).Get("/portal"),
	} {
		for _, want := range []string{"chat.example/widget.js", "window.bodyEnd = true", ".x{color:red}"} {
			if !strings.Contains(res.Body, want) {
				t.Errorf("the %s page is missing %q", name, want)
			}
		}
	}
	if header := c.ActingAs(contact).Get("/portal").Prop[string]("custom_html.portal_header"); header != "<p>Closed Dec 25</p>" {
		t.Errorf("the portal header is %q", header)
	}

	dashboard := c.ActingAs(owner).Get("/")
	if strings.Contains(dashboard.Body, "chat.example") {
		t.Error("custom scripts loaded on a staff page")
	}
	if strings.Contains(dashboard.Body, "Closed Dec 25") {
		t.Error("staff pages received the portal's custom markup")
	}

	c.ActingAs(owner).Put("/settings/branding/code", url.Values{
		"head": {`<script src="https://chat.example/widget.js"></script>`}, "on_staff_pages": {"true"},
	})
	if !strings.Contains(c.ActingAs(owner).Get("/").Body, "chat.example") {
		t.Error("custom scripts didn't load on staff pages once allowed")
	}
	if strings.Contains(c.ActingAs(owner).Get("/settings/branding/code").Body, `<script src="https://chat.example`) {
		t.Error("the custom code page ran the custom code")
	}

	t.Setenv("TRADEHALL_SAFE_MODE", "true")
	if strings.Contains(c.NewBrowser().Get("/login").Body, "chat.example") {
		t.Error("safe mode didn't turn custom code off")
	}
}

func TestTheFaviconIsUploadedAndLinked(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	if body := c.NewBrowser().Get("/login").Body; !strings.Contains(body, `<link rel="icon" href="/favicon.svg"`) {
		t.Error("without an upload, the login page doesn't link the Tradehall favicon")
	}
	c.NewBrowser().Get("/favicon.svg").AssertOK()
	c.NewBrowser().Get("/apple-touch-icon.png").AssertOK()

	c.ActingAs(owner).Upload("/settings/branding/favicon", nil, webtest.FakeImage("favicon", "icon.png", 180, 180)).
		AssertRedirect("/settings/branding")

	brand, err := branding.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if brand.FaviconURL == nil {
		t.Fatal("no favicon URL after uploading one")
	}
	c.NewBrowser().Get(*brand.FaviconURL).AssertOK().AssertHeader("Content-Type", "image/png")
	login := c.NewBrowser().Get("/login").Body
	if !strings.Contains(login, `<link rel="icon" href="/branding/favicon?v=`) {
		t.Error("the login page doesn't link the favicon")
	}
	if strings.Contains(login, `href="/favicon.svg"`) {
		t.Error("the uploaded favicon didn't replace the default one")
	}

	c.ActingAs(owner).Delete("/settings/branding/favicon")
	c.NewBrowser().Get("/branding/favicon").AssertNotFound()
}

func TestEmailsUseTheBusinessNameColourAndFooter(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	sent := mailtest.New(c)

	c.ActingAs(owner).Put("/settings/branding", url.Values{"name": {"Hudsonville Digital"}, "email_footer": {"Hudsonville Digital, 123 Main St"}})
	c.ActingAs(owner).PutJSON("/settings/branding/theme", theme("#0f766e"))

	err := mail.To(mail.Addr("new@example.test")).Send(c.Context(), mails.Invitation{Name: "Nia", Business: "Hudsonville Digital", InvitedBy: "Olivia", URL: "https://example.test/i"})
	if err != nil {
		t.Fatal(err)
	}

	sent.AssertSent(func(_ mails.Invitation, email *mail.Email) bool {
		for _, want := range []string{"<title>Hudsonville Digital</title>", "background-color: #0f766e", "Hudsonville Digital, 123 Main St"} {
			if !strings.Contains(email.HTML, want) {
				t.Errorf("the email is missing %q", want)
			}
		}
		return true
	})
}

func TestTheDarkModeLogoIsServedAlongsideTheLogoAndEmailsKeepTheLogo(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	sent := mailtest.New(c)

	c.ActingAs(owner).Upload("/settings/branding/logo", nil, webtest.FakeImage("logo", "logo.png", 400, 100)).
		AssertRedirect("/settings/branding")
	c.ActingAs(owner).Upload("/settings/branding/logo-dark", nil, webtest.FakeImage("logo_dark", "logo-dark.png", 400, 100)).
		AssertRedirect("/settings/branding")

	brand, err := branding.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if brand.LogoURL == nil || brand.DarkLogoURL == nil {
		t.Fatalf("want both logo URLs, got %v and %v", brand.LogoURL, brand.DarkLogoURL)
	}
	c.NewBrowser().Get(*brand.DarkLogoURL).AssertOK().AssertHeader("Content-Type", "image/png")

	err = mail.To(mail.Addr("new@example.test")).Send(c.Context(), mails.Invitation{Name: "Nia", Business: "Hudsonville Digital", InvitedBy: "Olivia", URL: "https://example.test/i"})
	if err != nil {
		t.Fatal(err)
	}
	sent.AssertSent(func(_ mails.Invitation, email *mail.Email) bool {
		if !strings.Contains(email.HTML, *brand.LogoURL) || strings.Contains(email.HTML, "/branding/logo-dark") {
			t.Error("the email should use the logo, not the dark mode logo")
		}
		return true
	})

	c.ActingAs(owner).Delete("/settings/branding/logo-dark")
	c.NewBrowser().Get("/branding/logo-dark").AssertNotFound()
	c.NewBrowser().Get(*brand.LogoURL).AssertOK()
}

func TestTheDarkModeLogoNeedsTheBrandingPermission(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c, "clients.view")

	c.ActingAs(tech).Upload("/settings/branding/logo-dark", nil, webtest.FakeImage("logo_dark", "logo-dark.png", 400, 100)).
		AssertForbidden()
}
