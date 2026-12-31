package project

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const helmArchive = "https://github.com/helm/helm/archive/7e037620.tar.gz"

// PrepareHelm downloads Helm once into dir/tree, with its libraries vendored so that they can
// be changed too, and returns that folder.
func PrepareHelm(dir string) (string, error) {
	tree := filepath.Join(dir, "tree")
	if _, err := os.Stat(filepath.Join(tree, "vendor", "modules.txt")); err == nil {
		return tree, nil
	}
	if err := os.RemoveAll(tree); err != nil {
		return "", err
	}
	if err := download(helmArchive, tree); err != nil {
		return "", fmt.Errorf("fetch Helm: %w", err)
	}
	if err := goCommand(tree, "mod", "vendor"); err != nil {
		return "", fmt.Errorf("vendor Helm: %w", err)
	}
	return tree, nil
}

// download unpacks a .tar.gz, without its top folder, into dst.
func download(url, dst string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	z, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	r := tar.NewReader(z)
	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := unpack(r, h, dst); err != nil {
			return err
		}
	}
}

func unpack(r io.Reader, h *tar.Header, dst string) error {
	_, name, _ := strings.Cut(h.Name, "/")
	if name == "" {
		return nil
	}
	if !filepath.IsLocal(name) {
		return fmt.Errorf("archive entry %q leaves the folder", h.Name)
	}
	path := filepath.Join(dst, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(path, 0o755)
	case tar.TypeSymlink:
		if !filepath.IsLocal(filepath.Join(filepath.Dir(name), h.Linkname)) {
			return fmt.Errorf("archive link %q leaves the folder", h.Name)
		}
		return os.Symlink(h.Linkname, path)
	case tar.TypeReg:
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(h.Mode).Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		return err
	}
	return nil
}
