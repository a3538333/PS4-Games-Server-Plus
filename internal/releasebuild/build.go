// SPDX-License-Identifier: GPL-2.0-only
package releasebuild

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/bodgit/sevenzip"
)

const toolVersion = "26.06"

type asset struct{ name, digest string }

var assets = map[string]asset{
	"windows/amd64": {"7z2606-x64.exe", "9b697f65ecc2d9b0152f5ee96d72dde522a7827690349d9307935dacf40f42ec"},
	"windows/arm64": {"7z2606-arm64.exe", "036a00d478ef81f4b4b85fb37b0f934d558341f3f51aa7d36d2a26454740e625"},
	"linux/amd64":   {"7z2606-linux-x64.tar.xz", "2b539cf067b2ad48e1baa5093dbaa8818b73542d1222a0ffde9dc5f2922ea62e"},
	"linux/arm64":   {"7z2606-linux-arm64.tar.xz", "edcc408aacce77da5223728f2eceb5e9f6dc713b8a9df934ad21e2a7f7560627"},
	"darwin/amd64":  {"7z2606-mac-x64.tar.xz", "3af68b124052da7fc2a246c96b0bea6a68bfee389baa788f4cead1a133445586"},
	"darwin/arm64":  {"7z2606-mac.tar.xz", "b6f17920b4240940461dac8ef4009891881ac44d2a5ead625ede2ec8472185dd"},
}

// Build embeds the target's official 7-Zip binaries without modifying the checkout.
func Build(goos, arch, version, output string) ([]byte, error) {
	target, exists := assets[goos+"/"+arch]
	if !exists {
		return nil, fmt.Errorf("no bundled 7-Zip for %s/%s", goos, arch)
	}
	raw, err := downloadAsset(target)
	if err != nil {
		return nil, err
	}
	payload, license, err := makeBundle(goos, arch, raw)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "ps4-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	bundle := filepath.Join(dir, "7zip.zip")
	if err := os.WriteFile(bundle, payload, 0600); err != nil {
		return nil, err
	}
	assetPath, err := filepath.Abs("internal/scanner/bundled/7zip.zip")
	if err != nil {
		return nil, err
	}
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{assetPath: bundle}})
	if err != nil {
		return nil, err
	}
	overlayPath := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0600); err != nil {
		return nil, err
	}
	cmd := exec.Command("go", "build", "-overlay", overlayPath, "-trimpath", "-ldflags", "-s -w -X main.version="+version, "-o", output, "./cmd/ps4-server")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return license, cmd.Run()
}

func downloadAsset(asset asset) ([]byte, error) {
	userCache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(userCache, "ps4server", "build", "7zip-"+toolVersion)
	filename := filepath.Join(cache, asset.name)
	matches := func(data []byte) bool {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:]) == asset.digest
	}
	if b, err := os.ReadFile(filename); err == nil && matches(b) {
		return b, nil
	}
	client := &http.Client{Timeout: 90 * time.Second}
	response, err := client.Get("https://github.com/ip7z/7zip/releases/download/" + toolVersion + "/" + asset.name)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("7-Zip download returned %s", response.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if !matches(raw) {
		return nil, fmt.Errorf("unexpected checksum for %s", asset.name)
	}
	if err := os.MkdirAll(cache, 0700); err == nil {
		// The cache is optional and every read is verified.
		_ = os.WriteFile(filename, raw, 0600)
	}
	return raw, nil
}

func makeBundle(goos, arch string, raw []byte) ([]byte, []byte, error) {
	var files map[string][]byte
	var err error
	executable := "7zz"
	switch {
	case goos == "windows" && arch == "arm64":
		executable = "7z.exe"
		files, err = unpackWindowsARM(raw)
	case goos == "windows":
		executable = "7z.exe"
		files, err = unpackWindowsInstaller(raw)
	default:
		files, err = unpackTarBundle(goos, raw)
	}
	if err != nil {
		return nil, nil, err
	}
	if goos == "windows" && len(files["7z.dll"]) == 0 {
		return nil, nil, errors.New("official 7-Zip installer has no 7z.dll")
	}
	if len(files[executable]) == 0 || len(files["License.txt"]) == 0 {
		return nil, nil, errors.New("official 7-Zip archive is missing the executable or license")
	}
	var payload bytes.Buffer
	archive := zip.NewWriter(&payload)
	for _, name := range []string{executable, "7z.dll", "License.txt"} {
		if data, ok := files[name]; ok {
			part, err := archive.Create(name)
			if err != nil {
				return nil, nil, err
			}
			if _, err := part.Write(data); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := archive.Close(); err != nil {
		return nil, nil, err
	}
	return payload.Bytes(), files["License.txt"], nil
}

func unpackWindowsInstaller(raw []byte) (map[string][]byte, error) {
	archive, err := sevenzip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, entry := range archive.File {
		name := path.Base(strings.ReplaceAll(entry.Name, "\\", "/"))
		if name != "7z.exe" && name != "7z.dll" && name != "License.txt" {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return nil, err
		}
		files[name], err = io.ReadAll(reader)
		if err := errors.Join(err, reader.Close()); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// The Windows ARM64 installer uses an ARM64 filter unsupported by the
// build-time Go archive reader. Extract it with verified host 7-Zip instead.
func unpackWindowsARM(raw []byte) (map[string][]byte, error) {
	hostOS, hostArch := runtime.GOOS, runtime.GOARCH
	if hostOS == "windows" {
		hostArch = "amd64"
	}
	host, ok := assets[hostOS+"/"+hostArch]
	if !ok {
		return nil, fmt.Errorf("no 7-Zip build tool for %s/%s", hostOS, hostArch)
	}
	archive, err := downloadAsset(host)
	if err != nil {
		return nil, err
	}
	var tool map[string][]byte
	executable := "7zz"
	if hostOS == "windows" {
		executable = "7z.exe"
		tool, err = unpackWindowsInstaller(archive)
	} else {
		tool, err = unpackTarBundle(hostOS, archive)
	}
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "ps4-sevenzip-arm-installer-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for name, content := range tool {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0700); err != nil {
			return nil, err
		}
	}
	installer := filepath.Join(dir, "installer.exe")
	if err := os.WriteFile(installer, raw, 0600); err != nil {
		return nil, err
	}
	outputDir := filepath.Join(dir, "files")
	names := []string{"7z.exe", "7z.dll", "License.txt"}
	args := append([]string{"x", "-y", "-o" + outputDir, "--", installer}, names...)
	cmd := exec.Command(filepath.Join(dir, executable), args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("unpack verified Windows ARM64 installer: %w: %s", err, output)
	}
	files := make(map[string][]byte, len(names))
	for _, name := range names {
		files[name], err = os.ReadFile(filepath.Join(outputDir, name))
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func unpackTarBundle(goos string, raw []byte) (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "ps4-sevenzip-release-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	archive := filepath.Join(dir, "7zip.tar.xz")
	if err := os.WriteFile(archive, raw, 0600); err != nil {
		return nil, err
	}
	binary := "7zz"
	if goos == "linux" {
		binary = "7zzs"
	}
	tar := "tar"
	if name, err := exec.LookPath("bsdtar"); err == nil {
		tar = name
	}
	cmd := exec.Command(tar, "-xJf", archive, "-C", dir, binary, "License.txt")
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("unpack verified 7-Zip release: %w: %s", err, output)
	}
	executable, err := os.ReadFile(filepath.Join(dir, binary))
	if err != nil {
		return nil, err
	}
	license, err := os.ReadFile(filepath.Join(dir, "License.txt"))
	if err != nil {
		return nil, err
	}
	return map[string][]byte{"7zz": executable, "License.txt": license}, nil
}
