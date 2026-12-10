package domains

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/httpclient"
	"go.laravel.com/numeric"

	stored "tradehall/core/settings"
)

const (
	namecheapKey        = "domains.namecheap"
	namecheapProduction = "https://api.namecheap.com/xml.response"
	namecheapSandbox    = "https://api.sandbox.namecheap.com/xml.response"
	// namecheapPageSize is the most domains.getList returns at once.
	namecheapPageSize = 100
	// namecheapMaxPages bounds a listing at 10,000 domains, so a bad TotalItems can't loop forever.
	namecheapMaxPages = 100
	// ipLookup answers with the address this server's requests come from, for the whitelist.
	ipLookup = "https://api.ipify.org"
)

// namecheapConnection is a Namecheap account's API access. The API refuses any request from an
// address not on the account's whitelist, so ClientIP must be this server's public IPv4 address.
type namecheapConnection struct {
	Username string
	APIUser  string
	APIKey   string
	ClientIP string
	Sandbox  bool
}

type storedNamecheap struct {
	Username string `json:"username"`
	APIUser  string `json:"api_user"`
	APIKey   string `json:"api_key"`
	ClientIP string `json:"client_ip"`
	Sandbox  bool   `json:"sandbox"`
}

func (c namecheapConnection) ready() bool {
	return c.Username != "" && c.APIKey != "" && c.ClientIP != ""
}

func (c namecheapConnection) apiUser() string {
	if c.APIUser != "" {
		return c.APIUser
	}

	return c.Username
}

func (c namecheapConnection) endpoint() string {
	if c.Sandbox {
		return namecheapSandbox
	}

	return namecheapProduction
}

// currentNamecheap is the saved connection, or none when nothing is saved or the key no longer
// decrypts.
func currentNamecheap(ctx context.Context) namecheapConnection {
	saved, err := savedNamecheap(ctx)
	if err != nil {
		slog.WarnContext(ctx, "domains: ignoring the saved Namecheap connection", "error", err)
		return namecheapConnection{}
	}

	return saved
}

func savedNamecheap(ctx context.Context) (namecheapConnection, error) {
	saved, ok, err := stored.Get[storedNamecheap](ctx, namecheapKey)
	if err != nil || !ok {
		return namecheapConnection{}, err
	}
	c := namecheapConnection{Username: saved.Username, APIUser: saved.APIUser, ClientIP: saved.ClientIP, Sandbox: saved.Sandbox}
	if saved.APIKey != "" {
		if c.APIKey, err = crypt.DecryptString(ctx, saved.APIKey); err != nil {
			return namecheapConnection{}, fmt.Errorf("the saved Namecheap API key no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}

	return c, nil
}

func saveNamecheap(ctx context.Context, c namecheapConnection) error {
	key, err := crypt.EncryptString(ctx, c.APIKey)
	if err != nil {
		return err
	}

	return stored.Put(ctx, namecheapKey, storedNamecheap{
		Username: c.Username, APIUser: c.APIUser, APIKey: key, ClientIP: c.ClientIP, Sandbox: c.Sandbox,
	})
}

var errNamecheapNotConnected = errors.New("Namecheap isn't connected. Connect it under Settings > Integrations")

// NamecheapError is an error Namecheap's API answered with.
type NamecheapError struct {
	Number  string
	Message string
}

func (e *NamecheapError) Error() string {
	message := strings.TrimSuffix(strings.TrimSpace(e.Message), ".")
	if e.whitelist() {
		return fmt.Sprintf("Namecheap refused the request (%s). Add this server's IP address to the whitelist under Profile › Tools › Business & Dev Tools › Namecheap API Access", message)
	}

	return fmt.Sprintf("Namecheap answered error %s: %s", e.Number, message)
}

// whitelist says whether the error is Namecheap refusing the address the request came from.
func (e *NamecheapError) whitelist() bool {
	lower := strings.ToLower(e.Message)

	return e.Number == "1011150" || strings.Contains(lower, "requestip") || strings.Contains(lower, "whitelist") ||
		strings.Contains(lower, "clientip") || strings.Contains(lower, "ip is not")
}

// key says whether the error is about the API key, user name, or API access being off.
func (e *NamecheapError) key() bool {
	lower := strings.ToLower(e.Message)

	return strings.Contains(lower, "api key") || strings.Contains(lower, "apikey") || strings.Contains(lower, "apiuser") ||
		strings.Contains(lower, "username") || strings.Contains(lower, "api access")
}

type namecheapEnvelope struct {
	Status string `xml:"Status,attr"`
	Errors []struct {
		Number  string `xml:"Number,attr"`
		Message string `xml:",chardata"`
	} `xml:"Errors>Error"`
	Response struct {
		Inner []byte `xml:",innerxml"`
	} `xml:"CommandResponse"`
}

// callNamecheap sends one command and returns the inside of its CommandResponse.
func callNamecheap(ctx context.Context, c namecheapConnection, command string, params url.Values) ([]byte, error) {
	if !c.ready() {
		return nil, errNamecheapNotConnected
	}
	query := url.Values{}
	for key, values := range params {
		query[key] = values
	}
	query.Set("ApiUser", c.apiUser())
	query.Set("ApiKey", c.APIKey)
	query.Set("UserName", c.Username)
	query.Set("ClientIp", c.ClientIP)
	query.Set("Command", command)

	response, err := httpclient.Accept("application/xml").Timeout(30*time.Second).Get(ctx, c.endpoint()+"?"+query.Encode())
	if err != nil {
		return nil, fmt.Errorf("couldn't reach Namecheap: %w", redactKey(err, c.APIKey))
	}
	if !response.Successful() {
		return nil, fmt.Errorf("Namecheap answered %d", response.Status)
	}
	var envelope namecheapEnvelope
	if err := xml.Unmarshal(response.Body, &envelope); err != nil {
		return nil, fmt.Errorf("Namecheap's answer wasn't readable: %w", err)
	}
	if !strings.EqualFold(envelope.Status, "OK") {
		if len(envelope.Errors) == 0 {
			return nil, &NamecheapError{Number: "unknown", Message: "no error detail"}
		}
		first := envelope.Errors[0]
		return nil, &NamecheapError{Number: first.Number, Message: first.Message}
	}

	return envelope.Response.Inner, nil
}

// redactKey keeps the API key, which travels in the query string, out of error messages.
func redactKey(err error, key string) error {
	if key == "" || !strings.Contains(err.Error(), key) {
		return err
	}

	return errors.New(strings.ReplaceAll(err.Error(), key, "[key]"))
}

// namecheapDomain is one domain as domains.getList returns it.
type namecheapDomain struct {
	Name       string `xml:"Name,attr"`
	Created    string `xml:"Created,attr"`
	Expires    string `xml:"Expires,attr"`
	IsExpired  string `xml:"IsExpired,attr"`
	IsLocked   string `xml:"IsLocked,attr"`
	AutoRenew  string `xml:"AutoRenew,attr"`
	WhoisGuard string `xml:"WhoisGuard,attr"`
	IsPremium  string `xml:"IsPremium,attr"`
}

func (d namecheapDomain) status() string {
	switch {
	case truthy(d.IsExpired):
		return "expired"
	case truthy(d.IsLocked):
		return "locked"
	}

	return "active"
}

// privacy turns WhoisGuard's ENABLED, DISABLED, or NOTPRESENT into the words Cloudflare uses.
func (d namecheapDomain) privacy() any {
	switch strings.ToUpper(strings.TrimSpace(d.WhoisGuard)) {
	case "ENABLED":
		return "redaction"
	case "DISABLED", "NOTPRESENT", "NOTALLOTED":
		return "off"
	}

	return nil
}

type namecheapList struct {
	Domains []namecheapDomain `xml:"DomainGetListResult>Domain"`
	Total   int               `xml:"Paging>TotalItems"`
}

// listNamecheap reads every domain in the account, a page at a time.
func listNamecheap(ctx context.Context, c namecheapConnection) ([]namecheapDomain, error) {
	all := []namecheapDomain{}
	for page := 1; page <= namecheapMaxPages; page++ {
		body, err := callNamecheap(ctx, c, "namecheap.domains.getList", url.Values{
			"PageSize": {strconv.Itoa(namecheapPageSize)}, "Page": {strconv.Itoa(page)}, "SortBy": {"NAME"},
		})
		if err != nil {
			return nil, err
		}
		var list namecheapList
		if err := xml.Unmarshal(wrap(body), &list); err != nil {
			return nil, fmt.Errorf("Namecheap's domain list wasn't readable: %w", err)
		}
		all = append(all, list.Domains...)
		if len(list.Domains) < namecheapPageSize || len(all) >= list.Total {
			return all, nil
		}
	}

	return all, nil
}

// NamecheapPrice is what Namecheap charges this account to renew a TLD for a year.
type NamecheapPrice struct {
	TLD      string          `json:"tld"`
	Price    numeric.Decimal `json:"price"`
	Currency string          `json:"currency"`
}

type namecheapPricing struct {
	Products []struct {
		Name   string `xml:"Name,attr"`
		Prices []struct {
			Duration       string `xml:"Duration,attr"`
			DurationType   string `xml:"DurationType,attr"`
			Price          string `xml:"Price,attr"`
			YourPrice      string `xml:"YourPrice,attr"`
			AdditionalCost string `xml:"AdditionalCost,attr"`
			Currency       string `xml:"Currency,attr"`
		} `xml:"Price"`
	} `xml:"UserGetPricingResult>ProductType>ProductCategory>Product"`
}

// renewalPrice asks Namecheap what renewing tld for one year costs this account: the account's
// own price (YourPrice) when it has one, plus any fee Namecheap adds on top, such as ICANN's. ok is
// false when Namecheap has no yearly renewal price for the TLD.
func renewalPrice(ctx context.Context, c namecheapConnection, tld string) (NamecheapPrice, bool, error) {
	tld = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tld), "."))
	body, err := callNamecheap(ctx, c, "namecheap.users.getPricing", url.Values{
		"ProductType": {"DOMAIN"}, "ActionName": {"RENEW"}, "ProductName": {tld},
	})
	if err != nil {
		return NamecheapPrice{}, false, err
	}
	var pricing namecheapPricing
	if err := xml.Unmarshal(wrap(body), &pricing); err != nil {
		return NamecheapPrice{}, false, fmt.Errorf("Namecheap's prices weren't readable: %w", err)
	}
	for _, product := range pricing.Products {
		if !strings.EqualFold(product.Name, tld) {
			continue
		}
		for _, price := range product.Prices {
			if strings.TrimSpace(price.Duration) != "1" || !strings.EqualFold(price.DurationType, "YEAR") {
				continue
			}
			amount, ok := money(price.YourPrice)
			if !ok || amount.Sign() <= 0 {
				if amount, ok = money(price.Price); !ok || amount.Sign() <= 0 {
					continue
				}
			}
			if fee, ok := money(price.AdditionalCost); ok && fee.Sign() > 0 {
				amount = amount.Add(fee)
			}
			currency := strings.ToUpper(strings.TrimSpace(price.Currency))
			if currency == "" {
				currency = "USD"
			}
			return NamecheapPrice{TLD: tld, Price: amount.Round(2), Currency: currency}, true, nil
		}
	}

	return NamecheapPrice{TLD: tld}, false, nil
}

// publicIP asks an outside service which address this server's requests come from, for
// Namecheap's whitelist.
func publicIP(ctx context.Context) (string, error) {
	response, err := httpclient.Timeout(10*time.Second).Get(ctx, ipLookup)
	if err != nil || !response.Successful() {
		return "", errors.New("couldn't work out this server's public IP address; enter it by hand")
	}
	ip := net.ParseIP(strings.TrimSpace(response.Text()))
	if ip == nil || ip.To4() == nil {
		return "", errors.New("this server's public address isn't IPv4, which Namecheap needs; enter its IPv4 address by hand")
	}

	return ip.String(), nil
}

// tldOf is everything after a domain's first label, such as "games" or "co.uk".
func tldOf(name string) string {
	if _, rest, ok := strings.Cut(name, "."); ok {
		return rest
	}

	return name
}

// wrap gives a CommandResponse's inner XML one root, so it unmarshals.
func wrap(inner []byte) []byte {
	return append(append([]byte("<r>"), inner...), []byte("</r>")...)
}

func truthy(s string) bool {
	return strings.EqualFold(strings.TrimSpace(s), "true")
}

func money(s string) (numeric.Decimal, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return numeric.Decimal{}, false
	}
	amount, err := numeric.Parse(s)

	return amount, err == nil
}

// namecheapDate reads Namecheap's MM/DD/YYYY dates.
func namecheapDate(s string) *time.Time {
	s = strings.TrimSpace(s)
	if field, _, ok := strings.Cut(s, " "); ok {
		s = field
	}
	t, err := time.Parse("01/02/2006", s)
	if err != nil {
		if t, err = time.Parse("1/2/2006", s); err != nil {
			return nil
		}
	}

	return &t
}
