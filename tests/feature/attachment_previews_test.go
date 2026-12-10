package feature_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core"
	"tradehall/core/files"
	"tradehall/core/tools"
	"tradehall/modules/agents"
	"tradehall/modules/support"
	"tradehall/tests"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

func sizeOf(t *testing.T, data []byte) (int, int) {
	t.Helper()

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	return cfg.Width, cfg.Height
}

func attachmentsOn(t *testing.T, c *laraveltest.Client, ticketID int64) map[string]support.TicketAttachment {
	t.Helper()

	all, err := model.Query[support.TicketAttachment]().WhereEq("ticket_id", ticketID).Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]support.TicketAttachment{}
	for _, a := range all {
		byName[a.Name] = a
	}

	return byName
}

func TestPicturesAndPDFsPreviewInline(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	_, contact, ticket := openTicket(t, c)
	staff := tests.StaffWith(c, "support.tickets.view")

	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID),
		url.Values{"body": {"Screenshot and the bill."}},
		webtest.File{Field: "attachments[]", Name: "screen.png", Content: pngOf(t, 1200, 600)},
		webtest.File{Field: "attachments[]", Name: "bill.pdf", Content: pdf},
		webtest.File{Field: "attachments[]", Name: "page.html", Content: []byte("<html><script>alert(1)</script></html>")},
	).AssertRedirectContains("/portal/tickets/")
	attached := attachmentsOn(t, c, ticket.ID)
	screen, bill, page := attached["screen.png"], attached["bill.pdf"], attached["page.html"]

	for _, base := range []string{
		fmt.Sprintf("/portal/tickets/%d/attachments/", ticket.ID),
		fmt.Sprintf("/tickets/%d/attachments/", ticket.ID),
	} {
		as := c.ActingAs(contact)
		if strings.HasPrefix(base, "/tickets") {
			as = c.ActingAs(staff)
		}

		as.Get(fmt.Sprintf("%s%d/preview", base, screen.ID)).AssertOK().
			AssertHeader("Content-Type", "image/png").
			AssertHeaderContains("Content-Disposition", "inline").
			AssertHeaderContains("Content-Security-Policy", "sandbox")

		res := as.Get(fmt.Sprintf("%s%d/preview", base, bill.ID)).AssertOK().
			AssertHeader("Content-Type", "application/pdf").
			AssertHeader("X-Content-Type-Options", "nosniff")
		if csp := res.Header.Get("Content-Security-Policy"); strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
			t.Errorf("a PDF's policy is %q", csp)
		}

		as.Get(fmt.Sprintf("%s%d/preview", base, page.ID)).AssertNotFound()
		as.Get(fmt.Sprintf("%s%d/thumbnail", base, bill.ID)).AssertNotFound()
	}

	thumb := c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d/attachments/%d/thumbnail", ticket.ID, screen.ID)).
		AssertOK().AssertHeader("Content-Type", "image/jpeg")
	if w, h := sizeOf(t, []byte(thumb.Body)); w != files.ThumbnailSize || h != files.ThumbnailSize/2 {
		t.Errorf("thumbnail is %dx%d", w, h)
	}
	c.Disk(files.UploadsDisk).AssertExists(screen.Path + ".thumb.jpg")
}

func TestClientsCantPreviewFilesOnInternalNotes(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	_, contact, ticket := openTicket(t, c)
	staff := tests.StaffWith(c, "support.tickets.view", "support.tickets.manage")

	c.ActingAs(staff).Upload(fmt.Sprintf("/tickets/%d/replies", ticket.ID),
		url.Values{"body": {"Their rack."}, "internal": {"true"}},
		webtest.File{Field: "attachments[]", Name: "rack.png", Content: pngOf(t, 40, 30)},
	).AssertRedirectContains("/tickets/")
	rack := attachmentsOn(t, c, ticket.ID)["rack.png"]

	for _, kind := range []string{"preview", "thumbnail"} {
		c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d/attachments/%d/%s", ticket.ID, rack.ID, kind)).AssertNotFound()
		c.ActingAs(staff).Get(fmt.Sprintf("/tickets/%d/attachments/%d/%s", ticket.ID, rack.ID, kind)).AssertOK()
	}
}

// withOrientation adds an EXIF block that says the camera was turned, as phones record it.
func withOrientation(t *testing.T, jpg []byte, orientation uint16) []byte {
	t.Helper()

	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01")
	entry := make([]byte, 12)
	binary.BigEndian.PutUint16(entry[0:], 0x0112)
	binary.BigEndian.PutUint16(entry[2:], 3)
	binary.BigEndian.PutUint32(entry[4:], 1)
	binary.BigEndian.PutUint16(entry[8:], orientation)
	tiff = append(append(tiff, entry...), 0, 0, 0, 0)

	segment := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(segment)+2))

	out := append([]byte{}, jpg[:2]...)
	out = append(out, app1...)
	out = append(out, segment...)

	return append(out, jpg[2:]...)
}

func TestThumbnailsOfPhoneCameraPhotosStandUpright(t *testing.T) {
	c := tests.New(t)

	var landscape bytes.Buffer
	if err := jpeg.Encode(&landscape, image.NewRGBA(image.Rect(0, 0, 1000, 500)), nil); err != nil {
		t.Fatal(err)
	}
	small, err := files.Shrink(c.Context(), withOrientation(t, landscape.Bytes(), 6), 400)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := sizeOf(t, small); w != 200 || h != 400 {
		t.Errorf("a photo taken sideways shrank to %dx%d, want 200x400", w, h)
	}
}

func TestToolsCanLookAtTicketAttachments(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	ctx := c.Context()
	_, contact, ticket := openTicket(t, c)
	staff := tests.StaffWith(c, "support.tickets.view", "mcp.connect")

	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID),
		url.Values{"body": {"Error and log."}},
		webtest.File{Field: "attachments[]", Name: "error.png", Content: pngOf(t, 3000, 1500)},
		webtest.File{Field: "attachments[]", Name: "app.log", Content: []byte("ERROR disk full\n")},
		webtest.File{Field: "attachments[]", Name: "bill.pdf", Content: pdf},
	).AssertRedirectContains("/portal/tickets/")
	attached := attachmentsOn(t, c, ticket.ID)

	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, staff, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}

	got, err := call("support_get_ticket", map[string]any{"ticket_id": ticket.ID})
	if err != nil {
		t.Fatal(err)
	}
	replies := got.(map[string]any)["replies"].([]support.TicketReply)
	if last := replies[len(replies)-1]; len(last.Attachments) != 3 {
		t.Errorf("the ticket's last reply lists %d attachments, want 3", len(last.Attachments))
	}

	picture, err := call("support_get_attachment", map[string]any{"ticket_id": ticket.ID, "attachment_id": attached["error.png"].ID})
	if err != nil {
		t.Fatal(err)
	}
	shown := tools.FilesOf(picture)
	if len(shown) != 1 || shown[0].ContentType != "image/jpeg" {
		t.Fatalf("the picture came back as %+v", shown)
	}
	if w, h := sizeOf(t, shown[0].Data); w != 1568 || h != 784 {
		t.Errorf("the model sees a %dx%d picture, want 1568x784", w, h)
	}
	if encoded, _ := json.Marshal(picture); strings.Contains(string(encoded), `"data"`) || !strings.Contains(string(encoded), "error.png") {
		t.Errorf("the result encodes as %s", encoded)
	}

	log, err := call("support_get_attachment", map[string]any{"ticket_id": ticket.ID, "attachment_id": attached["app.log"].ID})
	if err != nil {
		t.Fatal(err)
	}
	if text := log.(map[string]any)["text"]; text != "ERROR disk full\n" {
		t.Errorf("the log came back as %v", text)
	}

	if _, err := call("support_get_attachment", map[string]any{"ticket_id": ticket.ID, "attachment_id": 999999}); tools.KindOf(err) != tools.KindNotFound {
		t.Errorf("a missing attachment gave %v", err)
	}

	token := personalToken(t, c, staff)
	c.WithToken(token).PostJSON("/mcp", rpc("tools/call", map[string]any{
		"name": "support_get_attachment", "arguments": map[string]any{"ticket_id": ticket.ID, "attachment_id": attached["error.png"].ID},
	})).AssertOK().
		AssertJSONPath("result.isError", false).
		AssertJSONPath("result.content.1.type", "image").
		AssertJSONPath("result.content.1.mimeType", "image/jpeg")

	c.WithToken(token).PostJSON("/mcp", rpc("tools/call", map[string]any{
		"name": "support_get_attachment", "arguments": map[string]any{"ticket_id": ticket.ID, "attachment_id": attached["bill.pdf"].ID},
	})).AssertOK().
		AssertJSONPath("result.content.1.type", "resource").
		AssertJSONPath("result.content.1.resource.mimeType", "application/pdf")
}

func TestAgentsSeeAttachedPictures(t *testing.T) {
	c := tests.New(t, withClaude, laraveltest.FakeDisk(files.UploadsDisk))
	_, contact, ticket := openTicket(t, c)
	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID),
		url.Values{"body": {"See the error."}},
		webtest.File{Field: "attachments[]", Name: "error.png", Content: pngOf(t, 60, 40)},
	).AssertRedirectContains("/portal/tickets/")
	picture := attachmentsOn(t, c, ticket.ID)["error.png"]

	agent := agentWith(t, c, []string{"support.tickets.view"}, []agents.AgentTool{{Name: "support_get_attachment"}}, nil, nil)
	var sent []any
	httpclienttest.New(c).Respond(claudeAPI, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if len(sentMessages(req)) == 1 {
			return toolUse(map[string]any{"name": "support_get_attachment", "input": map[string]any{"ticket_id": ticket.ID, "attachment_id": picture.ID}})
		}
		sent = sentMessages(req)
		return finished("The router shows a red light.")
	}))
	owner := tests.Owner(c)

	c.ActingAs(owner).PostJSON(fmt.Sprintf("/agents/%d/runs", agent.ID), map[string]string{"input": "What's in the picture?"}).
		AssertRedirectContains("/agent-runs/")

	answer, _ := json.Marshal(sent[len(sent)-1])
	for _, want := range []string{`"type":"tool_result"`, `"type":"image"`, `"media_type":"image/jpeg"`} {
		if !strings.Contains(string(answer), want) {
			t.Fatalf("the tool's answer to Claude is missing %s: %.400s", want, answer)
		}
	}

	run, err := model.Query[agents.AgentRun]().WhereEq("agent_id", agent.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	tests.Page(c.ActingAs(owner).Get(fmt.Sprintf("/agent-runs/%d", run.ID)).AssertOK(), "Agents/Run").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("steps.1.content", func(content string) bool {
				return strings.Contains(content, "error.png") && strings.Contains(content, "(1 file shown to the agent)")
			})
		})
}
