// Package filestore keeps users' uploaded files (CVs, certificates, IDs) on the
// backend that STORAGE_DRIVER names.
//
// A file's path is only meaningful to the backend that stored it: switching
// drivers doesn't move existing files.
package filestore

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/storage"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

type Store interface {
	// Put stores the upload under dir and returns the path to keep for it.
	Put(ctx context.Context, dir string, file *web.Upload) (string, error)
	// PutBytes stores data that didn't arrive as an upload, such as a file
	// imported from Google Drive. ext is the extension without the dot.
	PutBytes(ctx context.Context, dir, ext string, data []byte) (string, error)
	Get(ctx context.Context, path string) ([]byte, error)
	Delete(ctx context.Context, path string) error
}

// R2Disk is the disk name New registers for Cloudflare R2 in bootstrap's configure.
const R2Disk = "r2"

// New picks the store for driver: "local" (default), "r2" or "cloudinary".
func New(env *config.Env) (Store, error) {
	switch driver := env.String("STORAGE_DRIVER", "local"); driver {
	case "local":
		return Disk{Name: "local"}, nil
	case "r2":
		if env.String("R2_BUCKET", "") == "" {
			return nil, fmt.Errorf("filestore: STORAGE_DRIVER=r2 needs R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY and R2_BUCKET")
		}
		return Disk{Name: R2Disk}, nil
	case "cloudinary":
		return NewCloudinary(env.String("CLOUDINARY_URL", ""))
	default:
		return nil, fmt.Errorf("filestore: unknown STORAGE_DRIVER %q (use local, r2 or cloudinary)", driver)
	}
}

// R2 describes the Cloudflare R2 bucket from the environment, or nil when none is set.
// R2 speaks the S3 protocol, so it's an ordinary S3 disk with R2's endpoint.
func R2(env *config.Env) *config.S3Disk {
	bucket := env.String("R2_BUCKET", "")
	if bucket == "" {
		return nil
	}
	return &config.S3Disk{
		Bucket:   bucket,
		Region:   "auto",
		Endpoint: fmt.Sprintf("https://%s.r2.cloudflarestorage.com", env.String("R2_ACCOUNT_ID", "")),
		Credentials: config.AWSCredentials{
			AccessKeyID:     env.String("R2_ACCESS_KEY_ID", ""),
			SecretAccessKey: env.String("R2_SECRET_ACCESS_KEY", ""),
		},
	}
}

// Disk stores files on one of the application's storage disks.
type Disk struct {
	Name string
}

func (d Disk) Put(ctx context.Context, dir string, file *web.Upload) (string, error) {
	return file.Store(ctx, storage.Use(d.Name), dir)
}

func (d Disk) PutBytes(ctx context.Context, dir, ext string, data []byte) (string, error) {
	path := strings.TrimSuffix(dir, "/") + "/" + str.Random(40)
	if ext != "" {
		path += "." + ext
	}

	return path, storage.Use(d.Name).Put(ctx, path, data)
}

func (d Disk) Get(ctx context.Context, path string) ([]byte, error) {
	return storage.Use(d.Name).Get(ctx, path)
}

func (d Disk) Delete(ctx context.Context, path string) error {
	return storage.Use(d.Name).Delete(ctx, path)
}
