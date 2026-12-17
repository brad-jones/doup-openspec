package src

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Unpack reads an archive in memory & returns the doup executable at its root: `doup`, or `doup.exe` for a windows
// archive. A `.zip` is read as a zip, anything else as a `.tar.gz`.
func Unpack(a *Asset, archive []byte) ([]byte, error) {
	name := "doup"
	if strings.Contains(a.Name, "-windows-") {
		name = "doup.exe"
	}
	var (
		found []byte
		err   error
	)
	if strings.HasSuffix(a.Name, ".zip") {
		found, err = unzip(archive, name)
	} else {
		found, err = untar(archive, name)
	}
	if err != nil {
		return nil, &UnpackError{Archive: a.Name, Name: name, Err: err}
	}
	if found == nil {
		return nil, &UnpackError{Archive: a.Name, Name: name}
	}
	return found, nil
}

// atRoot is whether an archive's entry is name at its root, eg: `doup` or `./doup`.
func atRoot(entry, name string) bool {
	return strings.TrimPrefix(entry, "./") == name
}

func untar(archive []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && atRoot(header.Name, name) {
			return io.ReadAll(tr)
		}
	}
}

func unzip(archive []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if !f.Mode().IsRegular() || !atRoot(f.Name, name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		data, err := io.ReadAll(rc)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		return data, nil
	}
	return nil, nil
}
