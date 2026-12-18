package filestore

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/web"
)

// Cloudinary stores files as raw assets with authenticated delivery: CVs and IDs
// are private, so they are only reachable through short-lived signed URLs.
type Cloudinary struct {
	cld *cloudinary.Cloudinary
}

const delivery = api.Authenticated

func NewCloudinary(url string) (*Cloudinary, error) {
	if url == "" {
		return nil, errors.New("filestore: STORAGE_DRIVER=cloudinary needs CLOUDINARY_URL (cloudinary://key:secret@cloud)")
	}
	cld, err := cloudinary.NewFromURL(url)
	if err != nil {
		return nil, fmt.Errorf("filestore: CLOUDINARY_URL: %w", err)
	}
	return &Cloudinary{cld: cld}, nil
}

func (c *Cloudinary) PutBytes(ctx context.Context, dir, ext string, data []byte) (string, error) {
	return c.upload(ctx, dir, "."+ext, bytes.NewReader(data))
}

func (c *Cloudinary) Put(ctx context.Context, dir string, file *web.Upload) (string, error) {
	f, err := file.Open()
	if err != nil {
		return "", err
	}
	defer f.Close()

	return c.upload(ctx, dir, filepath.Ext(file.Name), f)
}

func (c *Cloudinary) upload(ctx context.Context, dir, ext string, data io.Reader) (string, error) {
	// Raw assets keep their extension in the public ID, which downloads need.
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	publicID := fmt.Sprintf("njia/%s/%s%s", strings.Trim(dir, "/"), hex.EncodeToString(id), strings.ToLower(ext))

	res, err := c.cld.Upload.Upload(ctx, data, uploader.UploadParams{
		PublicID:     publicID,
		ResourceType: api.File,
		Type:         delivery,
	})
	if err != nil {
		return "", fmt.Errorf("filestore: cloudinary upload: %w", err)
	}
	if res.Error.Message != "" {
		return "", fmt.Errorf("filestore: cloudinary upload: %s", res.Error.Message)
	}
	return res.PublicID, nil
}

func (c *Cloudinary) Get(ctx context.Context, path string) ([]byte, error) {
	expires := date.Now(ctx).Add(5 * time.Minute)
	url, err := c.cld.Upload.PrivateDownloadURL(uploader.PrivateDownloadURLParams{
		PublicID:     path,
		DeliveryType: string(delivery),
		ResourceType: api.File,
		ExpiresAt:    &expires,
	})
	if err != nil {
		return nil, fmt.Errorf("filestore: cloudinary download url: %w", err)
	}
	res, err := httpclient.Get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("filestore: cloudinary download: %w", err)
	}
	if res.Failed() {
		return nil, fmt.Errorf("filestore: cloudinary download: status %d", res.Status)
	}
	return res.Body, nil
}

func (c *Cloudinary) Delete(ctx context.Context, path string) error {
	res, err := c.cld.Upload.Destroy(ctx, uploader.DestroyParams{
		PublicID:     path,
		Type:         string(delivery),
		ResourceType: string(api.File),
	})
	if err != nil {
		return fmt.Errorf("filestore: cloudinary delete: %w", err)
	}
	if res.Error.Message != "" {
		return fmt.Errorf("filestore: cloudinary delete: %s", res.Error.Message)
	}
	return nil
}
