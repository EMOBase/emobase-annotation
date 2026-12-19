// Package storage keeps image files in a local directory.
package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Images struct {
	dir          string
	communitySub string
}

// NewImages creates the community subdirectory and checks it is writable.
func NewImages(dir, communitySub string) (*Images, error) {
	s := &Images{dir: dir, communitySub: communitySub}
	community := filepath.Join(dir, communitySub)
	if err := os.MkdirAll(community, 0o755); err != nil {
		return nil, err
	}
	probe, err := os.CreateTemp(community, ".write-test-*")
	if err != nil {
		return nil, fmt.Errorf("directory %s is not writable: %w", community, err)
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return s, nil
}

// Save stores a community image under its id and returns the path relative to
// the image root.
func (s *Images) Save(id string, src io.Reader) (string, error) {
	rel := filepath.Join(s.communitySub, id)
	dst, err := os.OpenFile(filepath.Join(s.dir, rel), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(dst.Name())
		return "", err
	}
	return rel, dst.Close()
}

// resolve joins rel to the image root and refuses paths that leave it.
func (s *Images) resolve(rel string) (string, error) {
	full := filepath.Join(s.dir, rel)
	root := filepath.Clean(s.dir) + string(filepath.Separator)
	if !strings.HasPrefix(full, root) {
		return "", fmt.Errorf("image path %q is outside the image directory", rel)
	}
	return full, nil
}

func (s *Images) Open(rel string) (io.ReadCloser, error) {
	full, err := s.resolve(rel)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

// Delete removes an image file; one that is already gone is not an error.
func (s *Images) Delete(rel string) error {
	full, err := s.resolve(rel)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
