package bootstrap

import "go.laravel.com/web"

// secureHeaders adds what the framework's own security headers leave out. Strict-Transport-Security
// only goes out over HTTPS, so a server reached by IP over plain HTTP during setup still works, and
// it leaves out includeSubDomains since Tradehall usually lives on one subdomain of a business's
// domain.
func secureHeaders(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Header.Get("Referrer-Policy") == "" {
		res.Header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	}
	if r.IsSecure() && res.Header.Get("Strict-Transport-Security") == "" {
		res.Header.Set("Strict-Transport-Security", "max-age=31536000")
	}

	return res
}
