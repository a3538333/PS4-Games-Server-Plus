// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"archive/zip"
	"bytes"
	"embed"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed bundled/*
var embeddedSevenZip embed.FS

func openSevenZip() (string, func(), error) {
	data, err := embeddedSevenZip.ReadFile("bundled/7zip.zip")
	if errors.Is(err, fs.ErrNotExist) {
		executable, err := findSevenZip()
		return executable, func() {}, err
	}
	if err != nil {
		return "", nil, err
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp("", "ps4-sevenzip-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	executable := "7zz"
	if runtime.GOOS == "windows" {
		executable = "7z.exe"
	}
	for _, file := range archive.File {
		switch file.Name {
		case executable, "7z.dll", "License.txt":
		default:
			cleanup()
			return "", nil, errors.New("invalid embedded 7-Zip file")
		}
		mode := fs.FileMode(0600)
		if file.Name == executable {
			mode = 0700
		}
		if err := unpackEmbeddedFile(dir, file, mode); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	return filepath.Join(dir, executable), cleanup, nil
}

func unpackEmbeddedFile(dir string, file *zip.File, mode fs.FileMode) error {
	input, err := file.Open()
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(filepath.Join(dir, file.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(output, input)
	return errors.Join(err, output.Close())
}
