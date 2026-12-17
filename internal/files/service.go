package files

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

var ErrUnSupportedType = errors.New("unsupported type file")
var ErrFileTooLarge = errors.New("file too large")

type Service struct {
	MaxUploads int64
	Allowed    map[string]string
	Disk       string
}

const (
	FileTypeImage = "image"
	FileTypeVideo = "video"
)

func NewService(maxUploads int64, allowed map[string]string, disks string) *Service {
	return &Service{MaxUploads: maxUploads, Allowed: allowed, Disk: disks}
}

func (s *Service) Save(file io.Reader, dir string) (filePath string, fileType string, err error) {
	diskDir := filepath.Join(s.Disk, dir)

	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.EOF && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", "", err
	}
	head = head[:n]

	mime := http.DetectContentType(head)
	ext, ok := s.Allowed[mime]
	if !ok {
		return "", "", ErrUnSupportedType
	}

	switch {
	case strings.HasPrefix(mime, "image/"):
		fileType = FileTypeImage
	case strings.HasPrefix(mime, "video/"):
		fileType = FileTypeVideo
	default:
		return "", "", ErrUnSupportedType
	}

	if err := os.MkdirAll(diskDir, 0o755); err != nil {
		return "", "", err
	}

	name := uuid.NewString() + ext
	fullPath := filepath.Join(diskDir, name)

	dst, err := os.Create(fullPath)
	if err != nil {
		return "", "", err
	}

	// head (first bytes) + the rest of the file, capped at MaxUploads+1
	limited := io.LimitReader(io.MultiReader(bytes.NewReader(head), file), s.MaxUploads+1)
	written, err := io.Copy(dst, limited)
	if err == nil && written > s.MaxUploads {
		err = ErrFileTooLarge
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		os.Remove(fullPath)
		return "", "", err
	}

	return "/" + path.Join(s.Disk, dir, name), fileType, err
}

func (s *Service) FindAndDeleteFile(dir, name string) error {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // directory doesn't exist, nothing to delete
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}

	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == name {
			if err := os.Remove(p); err != nil {
				return err
			}
			return filepath.SkipAll // stop walking once it's deleted (Go 1.20+)
		}
		return nil
	})
}
