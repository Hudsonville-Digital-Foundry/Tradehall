package support

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
)

const (
	// maxAttachments and maxAttachmentKB bound one reply's files, from the browser or email.
	maxAttachments  = 5
	maxAttachmentKB = 10 * 1024
)

// TicketAttachment is a file on a reply. The file lives on the uploads disk (core/files), which is
// the storage volume or the bucket.
type TicketAttachment struct {
	ID            int64     `json:"id"`
	TicketID      int64     `json:"ticket_id"`
	TicketReplyID int64     `json:"ticket_reply_id"`
	Name          string    `json:"name"`
	ContentType   string    `json:"content_type"`
	Size          int64     `json:"size"`
	Path          string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// NewAttachment is a file to add to a reply.
type NewAttachment struct {
	Name string
	Data []byte
}

func createTicketAttachmentsTable(ctx context.Context) error {
	return schema.Create(ctx, "ticket_attachments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("ticket_id").Constrained().CascadeOnDelete()
		table.ForeignID("ticket_reply_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("content_type")
		table.BigInteger("size")
		table.String("path")
		table.Timestamps()
	})
}

// fromUploads reads a form's files.
func fromUploads(uploads []*web.Upload) ([]NewAttachment, error) {
	var attachments []NewAttachment
	for _, upload := range uploads {
		if upload == nil {
			continue
		}
		file, err := upload.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, NewAttachment{Name: upload.Name, Data: data})
	}

	return attachments, nil
}

// attach stores the files and records them on the reply. Files already stored are deleted if a
// later one fails, so a failed reply leaves nothing behind.
func attach(ctx context.Context, reply TicketReply, attachments []NewAttachment) ([]TicketAttachment, error) {
	if len(attachments) == 0 {
		return nil, nil
	}

	disk, err := files.Uploads(ctx)
	if err != nil {
		return nil, err
	}

	var stored []TicketAttachment
	cleanUp := func() {
		for _, a := range stored {
			_ = disk.Delete(context.WithoutCancel(ctx), a.Path)
		}
	}

	for _, attachment := range attachments {
		detected := mimetype.Detect(attachment.Data)
		name := cleanName(attachment.Name)
		p := fmt.Sprintf("tickets/%d/%s%s", reply.TicketID, strings.ToLower(str.Random(24)), detected.Extension())
		if err := disk.Put(ctx, p, attachment.Data); err != nil {
			cleanUp()
			return nil, err
		}

		record := TicketAttachment{
			TicketID:      reply.TicketID,
			TicketReplyID: reply.ID,
			Name:          name,
			ContentType:   detected.String(),
			Size:          int64(len(attachment.Data)),
			Path:          p,
		}
		stored = append(stored, record)
		if err := model.Create(ctx, &stored[len(stored)-1]); err != nil {
			cleanUp()
			return nil, err
		}
	}

	return stored, nil
}

// cleanName keeps the name people see, without folders or control characters.
func cleanName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	if len(name) > 200 {
		ext := path.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		name = name[:200-len(ext)] + ext
	}

	return name
}

// showAttachment downloads a file for staff who can see tickets.
func showAttachment(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), viewTickets); err != nil {
		return web.Fail(err)
	}

	ticket, err := model.FromRoute[Ticket](r, "ticket")
	if err != nil {
		return web.Fail(err)
	}

	return download(r, ticket, true)
}

// portalAttachment downloads a file for the ticket's client, except files on internal notes.
func portalAttachment(r *web.Request) *web.Response {
	ticket, failed := portalTicket(r, models.CurrentUser(r))
	if failed != nil {
		return failed
	}

	return download(r, ticket, false)
}

func download(r *web.Request, ticket Ticket, staff bool) *web.Response {
	attachment, err := model.Query[TicketAttachment]().
		WhereEq("ticket_id", ticket.ID).
		WhereEq("id", r.PathValue("attachment")).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	if !staff {
		reply, err := model.Find[TicketReply](r, attachment.TicketReplyID)
		if err != nil {
			return web.Fail(err)
		}
		if reply.Internal {
			return web.Abort(http.StatusNotFound)
		}
	}

	disk, err := files.Uploads(r)
	if err != nil {
		return web.Fail(err)
	}

	// Always a download, which Laravel sends with nosniff and a sandbox policy, so an HTML file
	// can't run as this site.
	return disk.Download(r, attachment.Path, attachment.Name)
}
