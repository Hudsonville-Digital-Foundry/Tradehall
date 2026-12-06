package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/backups"
	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/modules/support"
	"tradehall/tests"
)

var pdf = []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")

func withEnvBucket(t *testing.T, uploads string) *laraveltest.Client {
	return tests.New(t,
		laraveltest.Env(map[string]string{
			"TRADEHALL_S3_BUCKET":            "tradehall-test",
			"TRADEHALL_S3_ACCESS_KEY_ID":     "key",
			"TRADEHALL_S3_SECRET_ACCESS_KEY": "secret",
			"TRADEHALL_UPLOADS":              uploads,
		}),
		laraveltest.FakeDisk(files.BucketDisk, files.UploadsDisk, files.BackupsDisk),
	)
}

func TestStorageAndBackupSettingsNeedTheirPermission(t *testing.T) {
	c := tests.New(t)
	staff := tests.StaffWith(c, "clients.view")

	c.ActingAs(staff).Get("/settings/storage").AssertForbidden()
	c.ActingAs(staff).Get("/settings/backups").AssertForbidden()
	c.ActingAs(staff).Post("/settings/backups", nil).AssertForbidden()

	keeper := tests.StaffWith(c, access.Storage)
	c.ActingAs(keeper).Get("/settings/storage").AssertOK().AssertInertia("Settings/Storage")
	c.ActingAs(keeper).Get("/settings/backups").AssertOK().AssertInertia("Settings/Backups")
}

func TestUploadsCanOnlyGoToABucketThatIsSetUp(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).PutJSON("/settings/storage", map[string]any{"uploads": "bucket"}).AssertInvalid("uploads")
	c.ActingAs(owner).PutJSON("/settings/storage", map[string]any{"uploads": "local"}).AssertRedirect("/settings/storage")

	current, err := files.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if current.Uploads != files.Local || current.Bucket.Configured() {
		t.Errorf("settings %+v, want local uploads and no bucket", current)
	}
}

func TestABucketThatFailsItsTestIsNotSaved(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).PutJSON("/settings/storage", map[string]any{
		"uploads":           "local",
		"endpoint":          "http://127.0.0.1:1",
		"region":            "auto",
		"bucket":            "nowhere",
		"access_key_id":     "key",
		"secret_access_key": "secret",
	}).AssertInvalid("bucket")

	current, _ := files.Current(c.Context())
	if current.Bucket.Configured() {
		t.Errorf("saved a bucket that doesn't work: %+v", current.Bucket)
	}
}

func TestTheSavedBucketSecretIsEncryptedAndKept(t *testing.T) {
	c := tests.New(t)

	bucket := files.BucketSettings{Name: "b", AccessKeyID: "key", SecretAccessKey: "very-secret", Endpoint: "https://s3.test", Prefix: "/tradehall/"}
	if err := files.Save(c.Context(), files.Local, bucket); err != nil {
		t.Fatal(err)
	}
	raw, err := db.SelectOne[string](c.Context(), "select cast(value as text) from settings where key = ?", "files.storage")
	if err != nil || strings.Contains(raw, "very-secret") {
		t.Errorf("stored %q (%v), want the secret encrypted", raw, err)
	}

	bucket.SecretAccessKey = ""
	if err := files.Save(c.Context(), files.Bucket, bucket); err != nil {
		t.Fatal(err)
	}

	current, err := files.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if current.Bucket.SecretAccessKey != "very-secret" || !current.HasSecret || current.Bucket.Prefix != "tradehall" || current.Uploads != files.Bucket {
		t.Errorf("settings %+v", current)
	}
}

func TestTheEnvironmentsBucketWinsAndHoldsUploads(t *testing.T) {
	c := withEnvBucket(t, "bucket")
	_, contact, ticket := openTicket(t, c)

	current, err := files.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !current.BucketFromEnv || !current.UploadsFromEnv || current.Uploads != files.Bucket {
		t.Fatalf("settings %+v, want the environment's bucket", current)
	}

	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID),
		url.Values{"body": {"Here's the invoice."}},
		webtest.File{Field: "attachments[]", Name: "../../invoice.pdf", Content: pdf},
	).AssertRedirectContains("/portal/tickets/")

	attachment, err := model.Query[support.TicketAttachment]().WhereEq("ticket_id", ticket.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if attachment.Name != "invoice.pdf" || attachment.ContentType != "application/pdf" || attachment.Size != int64(len(pdf)) {
		t.Errorf("attachment %+v", attachment)
	}
	if !strings.HasPrefix(attachment.Path, fmt.Sprintf("tickets/%d/", ticket.ID)) || !strings.HasSuffix(attachment.Path, ".pdf") {
		t.Errorf("stored at %q", attachment.Path)
	}
	c.Disk(files.BucketDisk).AssertContents("files/"+attachment.Path, string(pdf))
	c.Disk(files.UploadsDisk).AssertMissing(attachment.Path)

	c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d/attachments/%d", ticket.ID, attachment.ID)).
		AssertOK().AssertHeaderContains("Content-Disposition", "attachment")
	c.ActingAs(tests.StaffWith(c, "support.tickets.view")).
		Get(fmt.Sprintf("/tickets/%d/attachments/%d", ticket.ID, attachment.ID)).AssertOK()
}

func TestUploadsMadeBeforeTheSwitchStillOpen(t *testing.T) {
	c := withEnvBucket(t, "bucket")
	_, contact, ticket := openTicket(t, c)

	reply, err := model.Query[support.TicketReply]().WhereEq("ticket_id", ticket.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	old := support.TicketAttachment{TicketID: ticket.ID, TicketReplyID: reply.ID, Name: "old.pdf", ContentType: "application/pdf", Size: 3, Path: "tickets/old.pdf"}
	if err := model.Create(c.Context(), &old); err != nil {
		t.Fatal(err)
	}
	c.Disk(files.UploadsDisk).Put(c.Context(), "tickets/old.pdf", []byte("old"))

	c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d/attachments/%d", ticket.ID, old.ID)).AssertOK()

	if copied, err := files.CopyLocalUploads(c.Context()); err != nil || copied != 1 {
		t.Fatalf("copied %d, %v; want 1", copied, err)
	}
	c.Disk(files.BucketDisk).AssertContents("files/tickets/old.pdf", "old")
}

func TestClientsCantOpenFilesOnInternalNotes(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	_, contact, ticket := openTicket(t, c)
	staff := tests.StaffWith(c, "support.tickets.view", "support.tickets.manage")

	c.ActingAs(staff).Upload(fmt.Sprintf("/tickets/%d/replies", ticket.ID),
		url.Values{"body": {"Their router config."}, "internal": {"true"}},
		webtest.File{Field: "attachments[]", Name: "config.pdf", Content: pdf},
	).AssertRedirectContains("/tickets/")

	attachment, err := model.Query[support.TicketAttachment]().WhereEq("ticket_id", ticket.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.Disk(files.UploadsDisk).AssertExists(attachment.Path)

	c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d/attachments/%d", ticket.ID, attachment.ID)).AssertNotFound()
	c.ActingAs(staff).Get(fmt.Sprintf("/tickets/%d/attachments/%d", ticket.ID, attachment.ID)).AssertOK()

	other := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(other).Get(fmt.Sprintf("/portal/tickets/%d/attachments/%d", ticket.ID, attachment.ID)).AssertNotFound()
}

func TestARepliesFilesAreLimited(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	_, contact, ticket := openTicket(t, c)

	var six []webtest.File
	for i := range 6 {
		six = append(six, webtest.File{Field: "attachments[]", Name: fmt.Sprintf("%d.pdf", i), Content: pdf})
	}
	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID), url.Values{"body": {"Files"}}, six...).
		AssertInvalid("attachments")
	c.AssertDatabaseMissing("ticket_attachments", db.Values{"ticket_id": ticket.ID})
}

func TestEmailedFilesBecomeAttachments(t *testing.T) {
	c := withInboundEmail(t)
	contact := tests.ContactOf(c, tests.Client(c))

	raw := strings.Join([]string{
		"From: Pat <" + contact.Email + ">",
		"To: " + supportAddress,
		"Subject: Error on startup",
		"Message-ID: <attachments@mail.test>",
		"Authentication-Results: mx.hdf.test; spf=pass smtp.mailfrom=client.test; dkim=pass",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="b1"`,
		"",
		"--b1",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Screenshot attached.",
		"--b1",
		"Content-Type: application/pdf",
		`Content-Disposition: attachment; filename="error.pdf"`,
		"",
		string(pdf),
		"--b1--",
		"",
	}, "\r\n")
	c.WithToken(inboundToken).PostBody("/support/inbound-email", "message/rfc822", []byte(raw)).AssertOK()
	record, err := model.Query[support.InboundEmail]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if record.Outcome != support.Opened {
		t.Fatalf("outcome %q (%s)", record.Outcome, record.Detail)
	}

	c.AssertDatabaseHas("ticket_attachments", db.Values{"ticket_id": *record.TicketID, "name": "error.pdf"})
	c.AssertDatabaseHas("ticket_replies", db.Values{"ticket_id": *record.TicketID, "body": "Screenshot attached."})
}

func TestBackupSchedulesAreSavedAndChecked(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).PutJSON("/settings/backups/schedule", map[string]any{
		"enabled": true, "frequency": "daily", "hour": 9, "keep": 14, "location": "bucket",
	}).AssertInvalid("location")
	c.ActingAs(owner).PutJSON("/settings/backups/schedule", map[string]any{
		"enabled": true, "frequency": "12h", "hour": 9, "keep": 14, "location": "local",
	}).AssertRedirect("/settings/backups")

	s, err := backups.CurrentSchedule(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if s.Frequency != backups.Every12Hours || s.Hour != 9 || s.Keep != 14 {
		t.Fatalf("schedule %+v", s)
	}

	at := func(hour int) time.Time { return time.Date(2026, 12, 6, hour, 5, 0, 0, time.UTC) }
	for hour, want := range map[int]bool{9: true, 21: true, 10: false, 3: false} {
		if due, err := backups.Due(c.Context(), s, at(hour)); err != nil || due != want {
			t.Errorf("due at %02d:05 = %v (%v), want %v", hour, due, err, want)
		}
	}

	ran := backups.Run{Trigger: backups.Scheduled, Location: files.Local, Status: backups.Succeeded, StartedAt: at(9)}
	if err := model.Create(c.Context(), &ran); err != nil {
		t.Fatal(err)
	}
	if due, _ := backups.Due(c.Context(), s, at(9).Add(30*time.Minute)); due {
		t.Error("due again in the same hour")
	}
	if due, _ := backups.Due(c.Context(), s, at(21)); !due {
		t.Error("not due twelve hours later")
	}

	s.Enabled = false
	if due, _ := backups.Due(c.Context(), s, at(21)); due {
		t.Error("due while turned off")
	}
}

func TestOldBackupsArePrunedAndDownloadable(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.BackupsDisk))
	owner := tests.Owner(c)
	disk := c.Disk(files.BackupsDisk)

	names := []string{
		"tradehall-2026-12-01-080000-v0.1.0.dump",
		"tradehall-2026-12-02-080000-v0.1.0.dump",
		"tradehall-2026-12-03-080000-v0.1.0.dump",
		"tradehall-2026-12-02-120000-before-restore.dump",
	}
	for _, name := range names {
		disk.Put(c.Context(), name, []byte("PGDMP"))
	}
	disk.Put(c.Context(), "notes.txt", []byte("not a backup"))

	deleted, err := backups.Prune(c.Context(), files.Local, 2)
	if err != nil || deleted != 1 {
		t.Fatalf("deleted %d, %v; want 1", deleted, err)
	}
	disk.AssertMissing(names[0]).AssertExists(names[1]).AssertExists(names[2]).AssertExists(names[3]).AssertExists("notes.txt")

	c.ActingAs(owner).Get("/settings/backups/local/"+names[2]).AssertOK().AssertHeaderContains("Content-Disposition", "attachment")
	c.ActingAs(owner).Get("/settings/backups/local/notes.txt").AssertNotFound()
	c.ActingAs(owner).Get("/settings/backups/elsewhere/" + names[2]).AssertNotFound()
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/settings/backups/local/" + names[2]).AssertForbidden()

	c.ActingAs(owner).Delete("/settings/backups/local/" + names[1]).AssertRedirect("/settings/backups")
	disk.AssertMissing(names[1])
}

func TestAFailedBackupShowsOnTheDashboard(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	failed := backups.Run{Trigger: backups.Scheduled, Location: files.Local, Status: backups.Failed, StartedAt: time.Now()}
	if err := model.Create(c.Context(), &failed); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).Get("/").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("backup_problem", "The last backup failed")
	})
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("backup_problem", nil)
	})
}

func TestFailedBackupsShowOnTheMonitoringPageAndCanBeRetried(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.BackupsDisk))
	tests.SkipOnSQLite(c, "retrying runs a backup, which copies the database file")
	owner := tests.Owner(c)

	failed := backups.Run{Trigger: backups.Scheduled, Location: files.Local, Status: backups.Failed, StartedAt: time.Now()}
	if err := model.Create(c.Context(), &failed); err != nil {
		t.Fatal(err)
	}

	problems := c.ActingAs(owner).Get("/monitoring").AssertOK().Prop[[]map[string]any]("problems")
	found := false
	for _, p := range problems {
		if p["source"] == "backups" && p["can_retry"] == true {
			found = true
		}
	}
	if !found {
		t.Fatalf("problems: %v", problems)
	}

	c.ActingAs(owner).From("/monitoring").PostJSON(fmt.Sprintf("/monitoring/runs/backups/%d/retries", failed.ID), nil).
		AssertRedirect("/monitoring")
	c.AssertDatabaseHas("backup_runs", db.Values{"trigger": "manual", "user_id": owner.ID})
}
