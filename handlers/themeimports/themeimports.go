package themeimports

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/httpclient"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/models"
)

// hosts are where a theme link may point. Tradehall fetches the link itself, so it only goes to
// the theme sites, never to an address on the server's own network.
var hosts = []string{"tweakcn.com", "www.tweakcn.com", "ui.shadcn.com"}

type Paste struct {
	Source string `json:"source"`
}

func (f *Paste) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Source, rule.Required, rule.Max(200_000)))
}

// Store reads a pasted theme, or the theme at a pasted tweakcn or shadcn link, for the theme
// editor to preview. Nothing is saved until the editor saves the theme.
func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[Paste]()
	if err != nil {
		return web.Fail(err)
	}

	source := strings.TrimSpace(form.Source)
	if link, ok := themeLink(source); ok {
		if source, err = fetch(r, link); err != nil {
			return invalid(err.Error())
		}
	}

	pasted, err := branding.ParseTheme(source)
	if err != nil {
		return invalid(err.Error())
	}

	return web.JSON(pasted)
}

func invalid(message string) *web.Response {
	return web.JSON(map[string]any{
		"message": message,
		"errors":  map[string][]string{"source": {message}},
	}).WithStatus(http.StatusUnprocessableEntity)
}

// themeLink turns a pasted tweakcn editor or registry link into the registry JSON's address.
func themeLink(source string) (string, bool) {
	if strings.ContainsAny(source, " \n{") || !strings.HasPrefix(source, "http") {
		return "", false
	}
	link, err := url.Parse(source)
	if err != nil {
		return "", false
	}

	// tweakcn's editor link, /themes/<id>, has its registry JSON at /r/themes/<id>.
	if strings.HasSuffix(link.Host, "tweakcn.com") && strings.HasPrefix(link.Path, "/themes/") {
		link.Path = "/r" + link.Path
	}
	link.Fragment = ""

	return link.String(), true
}

func fetch(ctx context.Context, link string) (string, error) {
	parsed, err := url.Parse(link)
	if err != nil || parsed.Scheme != "https" || !allowed(parsed.Hostname()) {
		return "", errors.New("Tradehall can only fetch themes from tweakcn.com and ui.shadcn.com. Paste the theme's CSS instead.")
	}

	res, err := httpclient.Accept("application/json").Get(ctx, link)
	if err != nil {
		return "", errors.New("Couldn't reach " + parsed.Hostname() + ". Paste the theme's CSS instead.")
	}
	if !res.Successful() {
		return "", errors.New("No theme at that link. Check it, or paste the theme's CSS instead.")
	}

	return res.Text(), nil
}

func allowed(host string) bool {
	for _, h := range hosts {
		if strings.EqualFold(host, h) {
			return true
		}
	}

	return false
}
