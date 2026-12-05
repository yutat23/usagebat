package selfupdate

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxExtractedBytes bounds what an archive may unpack to.
const maxExtractedBytes = 512 << 20

// extract unpacks the entries of an archive under prefix into dir, keeping
// their permissions. It refuses anything that could land outside dir or
// point elsewhere: absolute paths, "..", and links. The archive has been
// verified already; this is a second line, not the first.
func extract(archive, prefix, dir string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	var total int64
	found := false
	for _, f := range r.File {
		name := f.Name
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		clean := path.Clean(name)
		if path.IsAbs(name) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(name, "\\") {
			return fmt.Errorf("the archive holds an unsafe path: %s", name)
		}
		mode := f.Mode()
		target := filepath.Join(dir, filepath.FromSlash(clean))
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			return fmt.Errorf("the archive holds something that is not a plain file: %s", name)
		}
		total += int64(f.UncompressedSize64)
		if total > maxExtractedBytes {
			return errors.New("the archive unpacks to more than any release should")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := writeEntry(f, target, mode.Perm()|0o600); err != nil {
			return err
		}
		found = true
	}
	if !found {
		return fmt.Errorf("the archive has nothing under %s", prefix)
	}
	return nil
}

func writeEntry(f *zip.File, target string, perm os.FileMode) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(in, maxExtractedBytes)); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
