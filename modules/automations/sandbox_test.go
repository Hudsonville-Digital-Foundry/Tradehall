package automations

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeHost struct {
	logs  []string
	tools []string
}

func (h *fakeHost) Log(line string) { h.logs = append(h.logs, line) }
func (h *fakeHost) Fetch(jsontext.Value) (any, error) {
	return nil, errors.New("example.com isn't one of this automation's allowed domains.")
}
func (h *fakeHost) Mail(jsontext.Value) (any, error) { return map[string]any{"queued": true}, nil }
func (h *fakeHost) Tool(name string, arguments jsontext.Value) (any, error) {
	h.tools = append(h.tools, name+" "+string(arguments))
	return map[string]any{"client": map[string]any{"name": "Lakeshore"}}, nil
}

var limits = Limits{Timeout: 200 * time.Millisecond, Memory: 64 << 20}

func run(t *testing.T, code string) (*fakeHost, error) {
	t.Helper()
	h := &fakeHost{}
	err := gojaEngine{}.Run(context.Background(), code, jsontext.Value(`{"invoice":{"total":"650.00"},"client":{"id":7}}`), h, limits)

	return h, err
}

func TestAScriptReadsTheEventAndCallsTheHost(t *testing.T) {
	h, err := run(t, `export default async function (event, tradehall) {
  const found = await tradehall.tools.call("clients_get", { client_id: event.client.id });
  if (Number(event.invoice.total) > 500) console.log("big invoice for", found.client.name);
  tradehall.mail.send({ to: "owner", subject: "Hi" });
}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(h.logs, "|") != "big invoice for Lakeshore" || h.tools[0] != `clients_get {"client_id":7}` {
		t.Fatalf("logs %v, tools %v", h.logs, h.tools)
	}
}

func TestHostErrorsReachTheScriptAsCatchableErrors(t *testing.T) {
	h, err := run(t, `export default function (event, tradehall) {
  try { tradehall.http.fetch("https://example.com") } catch (e) { tradehall.log("caught: " + e.message) }
}`)
	if err != nil || len(h.logs) != 1 || h.logs[0] != "caught: example.com isn't one of this automation's allowed domains." {
		t.Fatalf("error %v, logs %v", err, h.logs)
	}
}

func TestARejectedPromiseFailsTheRunWithItsMessage(t *testing.T) {
	_, err := run(t, `export default async function () { throw new Error("no email on file") }`)
	if err == nil || err.Error() != "no email on file" {
		t.Fatalf("got %v", err)
	}
}

func TestARunawayLoopIsStopped(t *testing.T) {
	started := time.Now()
	_, err := run(t, `export default function () { for (;;) {} }`)
	if err == nil || !strings.Contains(err.Error(), "ran longer than 200ms") || time.Since(started) > 2*time.Second {
		t.Fatalf("got %v after %s", err, time.Since(started))
	}
}

func TestAMemoryHogIsStopped(t *testing.T) {
	h := &fakeHost{}
	err := gojaEngine{}.Run(context.Background(), `export default function () {
  const hog = []; for (;;) hog.push("x".repeat(1024) + hog.length)
}`, jsontext.Value(`{}`), h, Limits{Timeout: 10 * time.Second, Memory: 32 << 20})
	if err == nil || !strings.Contains(err.Error(), "more than 32 MB") {
		t.Fatalf("got %v", err)
	}
}

func TestDeepRecursionFails(t *testing.T) {
	_, err := run(t, `export default function f() { return f() }`)
	if err == nil {
		t.Fatal("expected a stack overflow")
	}
}

func TestTheScriptCantReachTheHostFunctions(t *testing.T) {
	h, err := run(t, `export default function (event, tradehall) {
  tradehall.log(typeof host, typeof require, typeof process, Object.isFrozen(tradehall.http));
}`)
	if err != nil || h.logs[0] != "undefined undefined undefined true" {
		t.Fatalf("error %v, logs %v", err, h.logs)
	}
}

func TestCheckWantsOneExportedFunction(t *testing.T) {
	for code, ok := range map[string]bool{
		`export default function (event, tradehall) {}`:          true,
		`function run(event) {}`:                                 false,
		`export default function (event) { if ( }`:               false,
		"export default function () {}\nexport default 1":        false,
		`export default async (event, tradehall) => { await 1 }`: true,
	} {
		if err := (gojaEngine{}).Check(code); (err == nil) != ok {
			t.Errorf("Check(%q) = %v", code, err)
		}
	}
}

func TestDomainsMatchThemselvesAndSubdomains(t *testing.T) {
	allowed := []string{"mailchimp.com", "*.hooks.example.com"}
	for host, want := range map[string]bool{
		"mailchimp.com": true, "us21.api.mailchimp.com": true, "evilmailchimp.com": false,
		"a.hooks.example.com": true, "example.com": false,
	} {
		if domainAllowed(allowed, host) != want {
			t.Errorf("domainAllowed(%q) = %v", host, !want)
		}
	}
}
