// Package files is where Tradehall keeps files: uploads such as ticket attachments, and database
// backups. Each lives in one of two places, a directory in the storage volume or an
// S3-compatible bucket (Amazon S3, Cloudflare R2, Backblaze B2, MinIO, RustFS, and the like).
//
// The bucket and where uploads go are set in Settings > File storage, or in the environment with
// the TRADEHALL_S3_* and TRADEHALL_UPLOADS variables, which then win over the settings page. Set
// them in the environment when the bucket holds your backups: restoring onto a new server needs
// the bucket before there is a database to read settings from.
package files

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"path"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"tradehall/core/settings"
)

// Location is where files are kept.
type Location string

const (
	// Local is a directory in the storage volume, under storage/app.
	Local Location = "local"
	// Bucket is the S3-compatible bucket.
	Bucket Location = "bucket"
)

func (l Location) Valid() bool { return l == Local || l == Bucket }

// The local disks, configured in bootstrap. Tests fake them with laraveltest.FakeDisk.
const (
	UploadsDisk = "files"
	BackupsDisk = "backups"
	// BucketDisk is the bucket the environment configures. A bucket saved on the settings page
	// is built on demand instead, since it can change while the app runs.
	BucketDisk = "bucket"
)

const settingsKey = "files.storage"

// BucketSettings is how to reach the bucket.
type BucketSettings struct {
	// Endpoint is the provider's S3 URL, such as https://<account>.r2.cloudflarestorage.com.
	// Empty means Amazon S3.
	Endpoint string `json:"endpoint"`
	Region   string `json:"region"`
	Name     string `json:"bucket"`
	// AccessKeyID and SecretAccessKey sign requests. The secret is stored encrypted.
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"-"`
	// PathStyle puts the bucket in the URL path, which MinIO and RustFS need.
	PathStyle bool `json:"path_style"`
	// Prefix is a folder inside the bucket for everything Tradehall writes, such as tradehall/,
	// so one bucket can serve several installs.
	Prefix string `json:"prefix"`
}

// Configured reports whether there is a bucket to use.
func (b BucketSettings) Configured() bool { return b.Name != "" }

// Settings is the file storage configuration in effect.
type Settings struct {
	Uploads Location       `json:"uploads"`
	Bucket  BucketSettings `json:"bucket"`
	// HasSecret is true when a secret access key is saved, without revealing it.
	HasSecret bool `json:"has_secret"`
	// UploadsFromEnv and BucketFromEnv are true when the environment sets them, so the settings
	// page can't change them.
	UploadsFromEnv bool `json:"uploads_from_env"`
	BucketFromEnv  bool `json:"bucket_from_env"`
}

// stored is what the settings page saves.
type stored struct {
	Uploads Location       `json:"uploads"`
	Bucket  BucketSettings `json:"bucket"`
	Secret  string         `json:"secret"`
}

// Files is the package that reads the environment's storage settings.
type Files struct {
	uploads Location
	bucket  BucketSettings
}

// New returns the package that registers the environment's file storage settings.
func New() *Files { return &Files{} }

func (f *Files) Register(app *laravel.Registrar) error {
	env := app.Env()

	f.uploads = Location(env.String("TRADEHALL_UPLOADS", ""))
	if f.uploads != "" && !f.uploads.Valid() {
		return fmt.Errorf("files: TRADEHALL_UPLOADS is %q; use local or bucket", f.uploads)
	}

	f.bucket = BucketFromEnv(env)
	if f.uploads == Bucket && !f.bucket.Configured() {
		return errors.New("files: TRADEHALL_UPLOADS is bucket, but TRADEHALL_S3_BUCKET isn't set")
	}

	app.Services(f)

	return nil
}

// BucketFromEnv reads the TRADEHALL_S3_* variables.
func BucketFromEnv(env *config.Env) BucketSettings {
	return BucketSettings{
		Endpoint:        env.String("TRADEHALL_S3_ENDPOINT", ""),
		Region:          env.String("TRADEHALL_S3_REGION", ""),
		Name:            env.String("TRADEHALL_S3_BUCKET", ""),
		AccessKeyID:     env.String("TRADEHALL_S3_ACCESS_KEY_ID", ""),
		SecretAccessKey: env.String("TRADEHALL_S3_SECRET_ACCESS_KEY", ""),
		PathStyle:       env.Bool("TRADEHALL_S3_PATH_STYLE", false),
		Prefix:          env.String("TRADEHALL_S3_PREFIX", ""),
	}
}

// Configure adds the local disks and, when the environment names a bucket, the bucket disk.
func Configure(cfg *config.Config, env *config.Env) {
	cfg.Filesystems.Disks[UploadsDisk] = config.LocalDisk{Root: "storage/app/files"}
	cfg.Filesystems.Disks[BackupsDisk] = config.LocalDisk{Root: "storage/app/backups"}

	if bucket := BucketFromEnv(env); bucket.Configured() {
		cfg.Filesystems.Disks[BucketDisk] = bucket.disk()
	}
}

func (b BucketSettings) disk() config.S3Disk {
	region := b.Region
	if region == "" && b.Endpoint != "" {
		// R2 wants auto, and most other providers accept any region with a custom endpoint.
		region = "auto"
	}

	return config.S3Disk{
		Bucket:    b.Name,
		Region:    region,
		Endpoint:  b.Endpoint,
		PathStyle: b.PathStyle,
		Credentials: config.AWSCredentials{
			AccessKeyID:     b.AccessKeyID,
			SecretAccessKey: b.SecretAccessKey,
		},
	}
}

func services(ctx context.Context) *Files {
	return laravel.ServicesOf[*Files](ctx)
}

// Current returns the settings in effect: the environment's, then the settings page's.
func Current(ctx context.Context) (Settings, error) {
	env := services(ctx)
	saved, _, err := settings.Get[stored](ctx, settingsKey)
	if err != nil {
		// backup:restore onto a new, empty database runs before there's a settings table.
		if exists, tableErr := schema.HasTable(ctx, "settings"); tableErr != nil || exists {
			return Settings{}, err
		}
	}

	current := Settings{Uploads: Local}
	if saved.Uploads.Valid() {
		current.Uploads = saved.Uploads
	}

	if env.bucket.Configured() {
		current.Bucket = env.bucket
		current.BucketFromEnv = true
		current.HasSecret = env.bucket.SecretAccessKey != ""
	} else {
		current.Bucket = saved.Bucket
		if saved.Secret != "" {
			encrypter, err := crypt.From(ctx)
			if err != nil {
				return Settings{}, err
			}
			secret, err := encrypter.DecryptString(saved.Secret)
			if err != nil {
				return Settings{}, fmt.Errorf("files: the saved bucket secret no longer decrypts (was APP_KEY changed?): %w", err)
			}
			current.Bucket.SecretAccessKey = secret
			current.HasSecret = true
		}
	}

	if env.uploads != "" {
		current.Uploads = env.uploads
		current.UploadsFromEnv = true
	}
	if current.Uploads == Bucket && !current.Bucket.Configured() {
		current.Uploads = Local
	}

	return current, nil
}

// Save stores the settings page's choices. A bucket the environment sets is left alone, and an
// empty SecretAccessKey keeps the saved one.
func Save(ctx context.Context, uploads Location, bucket BucketSettings) error {
	saved, _, err := settings.Get[stored](ctx, settingsKey)
	if err != nil {
		return err
	}

	saved.Uploads = uploads
	if !services(ctx).bucket.Configured() {
		secret := bucket.SecretAccessKey
		bucket.SecretAccessKey = ""
		bucket.Prefix = cleanPrefix(bucket.Prefix)
		if bucket.AccessKeyID != saved.Bucket.AccessKeyID && secret == "" {
			// A new key ID with the old secret can't work.
			saved.Secret = ""
		}
		saved.Bucket = bucket
		if secret != "" {
			encrypter, err := crypt.From(ctx)
			if err != nil {
				return err
			}
			saved.Secret = encrypter.EncryptString(secret)
		}
		if !bucket.Configured() {
			saved.Secret = ""
		}
	}

	return settings.Put(ctx, settingsKey, saved)
}

func cleanPrefix(prefix string) string {
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		return ""
	}

	return path.Clean(prefix)
}

// CheckUpload, when set, sees every new upload before it's written and may refuse it. A public
// demo sets it to cap and moderate what visitors upload.
var CheckUpload func(ctx context.Context, p string, contents []byte) error

// A Disk is one location, with the bucket's prefix applied to every path.
type Disk struct {
	Location Location
	disk     *storage.Disk
	prefix   string
	// uploads is true for the disk Uploads returns, whose writes CheckUpload sees.
	uploads bool
	// fallback is true for uploads in the bucket, which look in the storage volume for files
	// uploaded before the switch.
	fallback bool
}

// Uploads is where new uploads go. Reading falls back to the storage volume, so files uploaded
// before the switch to a bucket still open.
func Uploads(ctx context.Context) (*Disk, error) {
	current, err := Current(ctx)
	if err != nil {
		return nil, err
	}

	disk, err := open(ctx, current, current.Uploads, UploadsDisk, "files")
	if err != nil {
		return nil, err
	}
	disk.uploads = true

	return disk, nil
}

// Backups returns where backups are kept at location.
func Backups(ctx context.Context, location Location) (*Disk, error) {
	current, err := Current(ctx)
	if err != nil {
		return nil, err
	}

	return open(ctx, current, location, BackupsDisk, "backups")
}

// TestBucket writes, reads, and deletes a small file in the bucket, to check the settings work.
func TestBucket(ctx context.Context, bucket BucketSettings) error {
	disk, err := bucketDisk(ctx, Settings{Bucket: bucket})
	if err != nil {
		return err
	}
	d := &Disk{Location: Bucket, disk: disk, prefix: cleanPrefix(bucket.Prefix)}

	probe := ".tradehall-connection-test"
	if err := d.Put(ctx, probe, []byte("ok")); err != nil {
		return fmt.Errorf("couldn't write to the bucket: %w", err)
	}
	if _, err := d.disk.Get(ctx, d.path(probe)); err != nil {
		return fmt.Errorf("wrote to the bucket but couldn't read the file back: %w", err)
	}
	for _, err := range d.Files(ctx, "") {
		if err != nil {
			return fmt.Errorf("couldn't list the bucket's files: %w", err)
		}
		break
	}
	if err := d.Delete(ctx, probe); err != nil {
		return fmt.Errorf("couldn't delete from the bucket: %w", err)
	}

	return nil
}

func open(ctx context.Context, current Settings, location Location, localName, folder string) (*Disk, error) {
	if location != Bucket {
		return &Disk{Location: Local, disk: storage.Use(localName)}, nil
	}
	if !current.Bucket.Configured() {
		return nil, errors.New("files: no bucket is set up; add one in Settings > File storage")
	}

	disk, err := bucketDisk(ctx, current)
	if err != nil {
		return nil, err
	}

	prefix := path.Join(cleanPrefix(current.Bucket.Prefix), folder)

	return &Disk{Location: Bucket, disk: disk, prefix: prefix, fallback: localName == UploadsDisk}, nil
}

// built caches disks built from settings-page buckets, keyed by a hash of their settings.
var built sync.Map

func bucketDisk(ctx context.Context, current Settings) (*storage.Disk, error) {
	if current.BucketFromEnv {
		return storage.Use(BucketDisk), nil
	}

	b := current.Bucket
	key := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q|%q|%q|%q|%q|%t",
		b.Endpoint, b.Region, b.Name, b.AccessKeyID, b.SecretAccessKey, b.PathStyle)))
	if disk, ok := built.Load(key); ok {
		return disk.(*storage.Disk), nil
	}

	disk, err := storage.Build(ctx, b.disk())
	if err != nil {
		return nil, err
	}
	built.Store(key, disk)

	return disk, nil
}

func (d *Disk) path(p string) string {
	if d.prefix == "" {
		return p
	}

	return d.prefix + "/" + p
}

func (d *Disk) Put(ctx context.Context, p string, contents []byte) error {
	if d.uploads && CheckUpload != nil {
		if err := CheckUpload(ctx, p, contents); err != nil {
			return err
		}
	}

	return d.disk.Put(ctx, d.path(p), contents)
}

func (d *Disk) WriteStream(ctx context.Context, p string, r io.Reader) error {
	if d.uploads && CheckUpload != nil {
		contents, err := io.ReadAll(r)
		if err != nil {
			return err
		}

		return d.Put(ctx, p, contents)
	}

	return d.disk.WriteStream(ctx, d.path(p), r)
}

// ReadStream opens a file. For uploads in a bucket, a file the bucket doesn't have is looked for
// in the storage volume, where it was kept before the switch.
func (d *Disk) ReadStream(ctx context.Context, p string) (*storage.File, error) {
	file, err := d.disk.ReadStream(ctx, d.path(p))
	if errors.Is(err, fs.ErrNotExist) && d.fallsBack() {
		return storage.Use(UploadsDisk).ReadStream(ctx, p)
	}

	return file, err
}

func (d *Disk) Stat(ctx context.Context, p string) (storage.Metadata, error) {
	meta, err := d.disk.Stat(ctx, d.path(p))
	if errors.Is(err, fs.ErrNotExist) && d.fallsBack() {
		return storage.Use(UploadsDisk).Stat(ctx, p)
	}

	return meta, err
}

func (d *Disk) fallsBack() bool {
	return d.fallback
}

func (d *Disk) Exists(ctx context.Context, p string) (bool, error) {
	return d.disk.Exists(ctx, d.path(p))
}

func (d *Disk) Delete(ctx context.Context, p string) error {
	if err := d.disk.Delete(ctx, d.path(p)); err != nil {
		return err
	}
	if d.fallsBack() {
		return storage.Use(UploadsDisk).Delete(ctx, p)
	}

	return nil
}

// Files lists the files directly in a directory, with paths relative to the disk.
func (d *Disk) Files(ctx context.Context, directory string) iter.Seq2[string, error] {
	return d.list(ctx, directory, false)
}

// AllFiles lists every file under a directory, with paths relative to the disk.
func (d *Disk) AllFiles(ctx context.Context, directory string) iter.Seq2[string, error] {
	return d.list(ctx, directory, true)
}

func (d *Disk) list(ctx context.Context, directory string, recursive bool) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		dir := directory
		if d.prefix != "" {
			dir = strings.TrimSuffix(d.path(directory), "/")
		}
		list := d.disk.Files
		if recursive {
			list = d.disk.AllFiles
		}
		for p, err := range list(ctx, dir) {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return
				}
				yield("", err)
				return
			}
			if d.prefix != "" {
				p = strings.TrimPrefix(p, d.prefix+"/")
			}
			if !yield(p, nil) {
				return
			}
		}
	}
}

// Download answers with the file as a download named name, or 404 when it's missing.
func (d *Disk) Download(r *web.Request, p, name string) *web.Response {
	disk, at, failed := d.locate(r, p)
	if failed != nil {
		return failed
	}

	return web.DiskDownload(disk, at, name)
}

// Show answers with the file to display in the browser, such as a photo, or 404 when it's
// missing. Only show files whose type the caller checked: the response is sandboxed, but an
// image tag can't use a download.
func (d *Disk) Show(r *web.Request, p, contentType string) *web.Response {
	disk, at, failed := d.locate(r, p)
	if failed != nil {
		return failed
	}
	res := web.DiskFile(disk, at)
	res.Header.Set("Content-Type", contentType)
	res.Header.Set("Cache-Control", "private, max-age=86400")

	return res
}

func (d *Disk) locate(r *web.Request, p string) (*storage.Disk, string, *web.Response) {
	if _, err := d.Stat(r, p); errors.Is(err, fs.ErrNotExist) {
		return nil, "", web.Abort(404)
	} else if err != nil {
		return nil, "", web.Fail(err)
	}

	disk, at := d.disk, d.path(p)
	if exists, err := d.disk.Exists(r, at); err == nil && !exists && d.fallsBack() {
		disk, at = storage.Use(UploadsDisk), p
	}

	return disk, at, nil
}

// CopyLocalUploads copies every upload in the storage volume to the bucket, skipping files the
// bucket already has, and returns how many it copied.
func CopyLocalUploads(ctx context.Context) (int, error) {
	current, err := Current(ctx)
	if err != nil {
		return 0, err
	}
	target, err := open(ctx, current, Bucket, UploadsDisk, "files")
	if err != nil {
		return 0, err
	}

	local := storage.Use(UploadsDisk)
	copied := 0
	for p, err := range local.AllFiles(ctx, "") {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			return copied, err
		}
		if exists, err := target.disk.Exists(ctx, target.path(p)); err != nil {
			return copied, err
		} else if exists {
			continue
		}
		if err := copyFile(ctx, local, p, target); err != nil {
			return copied, err
		}
		copied++
	}

	return copied, nil
}

func copyFile(ctx context.Context, from *storage.Disk, p string, to *Disk) error {
	file, err := from.ReadStream(ctx, p)
	if err != nil {
		return err
	}
	defer file.Close()

	return to.WriteStream(ctx, p, file)
}

// LocalUploadCount counts the uploads in the storage volume.
func LocalUploadCount(ctx context.Context) (int, error) {
	count := 0
	for _, err := range storage.Use(UploadsDisk).AllFiles(ctx, "") {
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}
