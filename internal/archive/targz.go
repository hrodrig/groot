package archive

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// archiveFilePerm is the mode for newly written .tar.gz archives (archive-trust #102).
const archiveFilePerm = 0o600

// DirToTarGz creates a tar.gz file from sourceDir.
// Close errors on the tar, gzip, and destination file fail the call (archive-trust #103).
func DirToTarGz(sourceDir, archivePath string) (err error) {
	dst, err := os.OpenFile(archivePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, archiveFilePerm) // #nosec G304 -- archive path is the collect output path chosen by this process
	if err != nil {
		return fmt.Errorf("create archive file: %w", err)
	}
	defer func() { assignCloseErr(&err, "archive file", dst) }()

	gzWriter := gzip.NewWriter(dst)
	defer func() { assignCloseErr(&err, "gzip writer", gzWriter) }()

	tarWriter := tar.NewWriter(gzWriter)
	defer func() { assignCloseErr(&err, "tar writer", tarWriter) }()

	// Prefix every member with the capture folder name so extraction creates
	// "<timestamp>/…" instead of dumping kube-system/, extras/, etc. at the tar root.
	rootPrefix := strings.Trim(filepath.ToSlash(filepath.Base(sourceDir)), "/")
	return walkDirIntoTar(sourceDir, rootPrefix, tarWriter)
}

func assignCloseErr(dst *error, label string, c io.Closer) {
	if cerr := c.Close(); cerr != nil && *dst == nil {
		*dst = fmt.Errorf("close %s: %w", label, cerr)
	}
}

func walkDirIntoTar(sourceDir, rootPrefix string, tw *tar.Writer) error {
	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == sourceDir {
			return nil
		}
		return writeTarEntry(tw, sourceDir, rootPrefix, path, info)
	})
}

func writeTarEntry(tw *tar.Writer, sourceDir, rootPrefix, path string, info os.FileInfo) error {
	relPath, err := filepath.Rel(sourceDir, path)
	if err != nil {
		return fmt.Errorf("relative path: %w", err)
	}

	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return fmt.Errorf("header: %w", err)
	}
	if rootPrefix == "" {
		header.Name = filepath.ToSlash(relPath)
	} else {
		header.Name = rootPrefix + "/" + filepath.ToSlash(relPath)
	}

	if err := tw.WriteHeader(header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	if info.IsDir() {
		return nil
	}
	return copyFileToTar(tw, path)
}

func copyFileToTar(tw *tar.Writer, path string) error {
	src, err := os.Open(path) // #nosec G304 -- path comes from walking the capture directory being archived
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := io.Copy(tw, src); err != nil {
		_ = src.Close()
		return fmt.Errorf("copy %s: %w", path, err)
	}
	if err := src.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}
