package projects

import (
	"context"
	"fmt"
	"html/template"
	"io"
	"path"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"tradehall/core/files"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

const (
	// maxFiles and maxFileKB bound the files on one comment.
	maxFiles  = 10
	maxFileKB = 25 * 1024
)

// Comment is a message on a project's discussion, from staff or the client. Internal comments are
// staff notes the client never sees.
type Comment struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	UserID    int64  `json:"user_id"`
	Body      string `json:"body"`
	// BodyHTML is a staff member's Body rendered from Markdown. Clients write plain text, often by
	// email, where a signature's "--" would turn the line above it into a heading. It isn't stored.
	BodyHTML  template.HTML `json:"body_html,omitzero" db:"-"`
	Internal  bool          `json:"internal" db:",default"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`

	User  *models.User `json:"user,omitzero" model:"belongs_to"`
	Files []File       `json:"files,omitempty" model:"has_many,foreign_key=comment_id"`
}

func (Comment) TableName() string { return "project_comments" }

// File is a file shared on a project, posted with a comment. It lives on the uploads disk.
type File struct {
	ID          int64     `json:"id"`
	ProjectID   int64     `json:"project_id"`
	CommentID   int64     `json:"comment_id"`
	UserID      int64     `json:"user_id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	Path        string    `json:"-"`
	Internal    bool      `json:"internal" db:",default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (File) TableName() string { return "project_files" }

// NewFile is a file to share with a comment.
type NewFile struct {
	Name string
	Data []byte
}

// Portal says what the client sees of a project.
type Portal struct {
	Visible    bool `json:"portal_visible"`
	Tasks      bool `json:"portal_tasks"`
	Milestones bool `json:"portal_milestones"`
}

// CommentPosted is dispatched when anyone comments on a project, internal notes included.
type CommentPosted struct {
	Project Project
	Comment Comment
	Author  models.User
	Files   []File
}

// PostComment adds a comment with its files to a project's discussion. A client can't post an
// internal note.
func PostComment(ctx context.Context, project Project, author models.User, body string, internal bool, uploads []NewFile) (Comment, error) {
	if !author.IsStaff() {
		internal = false
	}

	disk, err := files.Uploads(ctx)
	if err != nil {
		return Comment{}, err
	}

	var stored []File
	comment := Comment{ProjectID: project.ID, UserID: author.ID, Body: strings.TrimSpace(body), Internal: internal}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &comment); err != nil {
			return err
		}
		for _, upload := range uploads {
			detected := mimetype.Detect(upload.Data)
			p := fmt.Sprintf("projects/%d/%s%s", project.ID, strings.ToLower(str.Random(24)), detected.Extension())
			if err := disk.Put(ctx, p, upload.Data); err != nil {
				return err
			}
			file := File{
				ProjectID:   project.ID,
				CommentID:   comment.ID,
				UserID:      author.ID,
				Name:        cleanName(upload.Name),
				ContentType: detected.String(),
				Size:        int64(len(upload.Data)),
				Path:        p,
				Internal:    internal,
			}
			stored = append(stored, file)
			if err := model.Create(ctx, &stored[len(stored)-1]); err != nil {
				return err
			}
		}

		comment.Files = stored
		comment.User = &author

		return event.Dispatch(ctx, CommentPosted{Project: project, Comment: comment, Author: author, Files: stored})
	})
	if err != nil {
		for _, file := range stored {
			_ = disk.Delete(context.WithoutCancel(ctx), file.Path)
		}

		return Comment{}, err
	}

	return comment, nil
}

// SetPortal changes what the client sees of a project.
func SetPortal(ctx context.Context, project *Project, portal Portal) error {
	return model.Update(ctx, project, db.Values{
		"portal_visible":    portal.Visible,
		"portal_tasks":      portal.Tasks,
		"portal_milestones": portal.Milestones,
	})
}

// discussion is a project's comments with their authors and files, oldest first.
func discussion(ctx context.Context, projectID int64, staff bool) ([]Comment, error) {
	query := model.Query[Comment]().With("user").With("files").WhereEq("project_id", projectID)
	if !staff {
		query = query.WhereEq("internal", false)
	}

	comments, err := query.OrderBy("id").Get(ctx)
	for i, comment := range comments {
		if comment.User != nil && comment.User.IsStaff() {
			comments[i].BodyHTML = markdown.Note(comment.Body)
		}
	}

	return comments, err
}

func readUploads(uploads []*web.Upload) ([]NewFile, error) {
	var read []NewFile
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
		read = append(read, NewFile{Name: upload.Name, Data: data})
	}

	return read, nil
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

func addCollaboration(ctx context.Context) error {
	err := schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.Boolean("portal_visible").Default(true)
		table.Boolean("portal_tasks").Default(true)
		table.Boolean("portal_milestones").Default(true)
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "project_comments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Text("body")
		table.Boolean("internal").Default(false)
		table.Timestamps()

		table.Index("project_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "project_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.ForeignID("comment_id").References("project_comments").CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("content_type")
		table.BigInteger("size")
		table.String("path")
		table.Boolean("internal").Default(false)
		table.Timestamps()

		table.Index("project_id")
	})
}
