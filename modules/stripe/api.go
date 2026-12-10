package stripe

import (
	"context"
	"net/http"
	"net/url"

	"go.laravel.com/httpclient"
	"go.laravel.com/web"
)

// A thin client for the handful of Stripe endpoints Tradehall uses. It goes through Laravel's HTTP
// client, so tests fake Stripe with httpclienttest.

const base = "https://api.stripe.com/v1"

// Object is a Stripe API object, decoded loosely.
type Object map[string]any

// Get follows keys into nested objects, returning nil when one is missing.
func (o Object) Get(keys ...string) any {
	var value any = map[string]any(o)
	for _, key := range keys {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[key]
	}

	return value
}

// String is the string at keys, or "".
func (o Object) String(keys ...string) string {
	text, _ := o.Get(keys...).(string)

	return text
}

// Refused is a request Stripe refused, with Stripe's own message.
type Refused struct {
	Status  int
	Message string
	Body    Object
}

func (e *Refused) Error() string {
	return "Stripe refused the request: " + e.Message
}

func client(ctx context.Context) (*httpclient.Client, error) {
	key := settings(ctx).SecretKey
	if key == "" {
		return nil, &web.Error{Status: http.StatusServiceUnavailable, Message: "Online payments aren't set up yet."}
	}

	return httpclient.Token(key), nil
}

// post sends a form to Stripe. A refusal comes back as a *Refused error.
func post(ctx context.Context, path string, params url.Values, idempotencyKey string) (Object, error) {
	c, err := client(ctx)
	if err != nil {
		return nil, err
	}

	c = c.Form(params)
	if idempotencyKey != "" {
		c = c.Header("Idempotency-Key", idempotencyKey)
	}

	response, err := c.Post(ctx, base+path)
	if err != nil {
		return nil, err
	}

	return read(response)
}

func del(ctx context.Context, path string) (Object, error) {
	c, err := client(ctx)
	if err != nil {
		return nil, err
	}

	response, err := c.Delete(ctx, base+path)
	if err != nil {
		return nil, err
	}

	return read(response)
}

func get(ctx context.Context, path string, query url.Values) (Object, error) {
	c, err := client(ctx)
	if err != nil {
		return nil, err
	}

	response, err := c.Query(query).Get(ctx, base+path)
	if err != nil {
		return nil, err
	}

	return read(response)
}

func read(response *httpclient.Response) (Object, error) {
	body, err := response.JSON[Object]()
	if err != nil {
		body = Object{}
	}

	if response.Successful() {
		return body, nil
	}

	message := body.String("error", "message")
	if message == "" {
		message = "Stripe refused the request."
	}

	return nil, &Refused{Status: response.Status, Message: message, Body: body}
}

// asBadGateway turns Stripe's refusal into an error page for requests that can't go on without it.
func asBadGateway(err error) error {
	if refused, ok := err.(*Refused); ok {
		return &web.Error{Status: http.StatusBadGateway, Message: refused.Error()}
	}

	return err
}

// Ready says whether a Stripe secret key is set, from STRIPE_SECRET or Settings > Integrations.
func Ready(ctx context.Context) bool {
	return settingsReady(ctx)
}

// Live says whether the key in use is a live-mode key.
func Live(ctx context.Context) bool {
	return mode(settings(ctx).SecretKey) == "live"
}

// Get reads from Stripe's API with the connected account's key, for other modules that read
// their own Stripe objects, such as the back office's bank accounts. A refusal is a *Refused.
func Get(ctx context.Context, path string, query url.Values) (Object, error) {
	return get(ctx, path, query)
}

// Post sends a form to Stripe's API with the connected account's key. A refusal is a *Refused.
func Post(ctx context.Context, path string, params url.Values, idempotencyKey string) (Object, error) {
	return post(ctx, path, params, idempotencyKey)
}
