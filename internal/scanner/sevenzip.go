// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

type sevenZipMember struct {
	name, method string
	size         uint64
	crc          uint32
}

func findSevenZip() (string, error) {
	for _, name := range []string{"7zz", "7z"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("7-Zip executable not found on PATH (7zz or 7z)")
}

// Inspect the archive before extracting a member. Paths returned by 7-Zip
// are used as member selectors only. The scanner owns all destination paths.
func listSevenZip(ctx context.Context, executable, source string, volumeCount int, sourceBytes int64) ([]sevenZipMember, error) {
	reader, err := startSevenZip(ctx, executable, "l", "-slt", "-bd", "-sccUTF-8", "--", source)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	headers := map[string]string{}
	fields := map[string]string{}
	inEntries := false
	var members []sevenZipMember
	addMember := func() error {
		name := fields["Path"]
		if name == "" || fields["Folder"] == "+" || !keepArchiveFile(strings.ReplaceAll(name, "\\", "/")) {
			return nil
		}
		if fields["Encrypted"] != "-" && fields["Encrypted"] != "" {
			return fmt.Errorf("password-protected archive entry: %q", name)
		}
		if fields["Symbolic Link"] != "" || fields["Hard Link"] != "" || strings.HasPrefix(fields["Mode"], "l") {
			return fmt.Errorf("archive entry is a link: %q", name)
		}
		size, err := strconv.ParseUint(fields["Size"], 10, 63)
		if err != nil {
			return fmt.Errorf("invalid size for archive entry: %q", name)
		}
		var crc uint64
		if fields["CRC"] != "" {
			crc, err = strconv.ParseUint(fields["CRC"], 16, 32)
			if err != nil {
				return fmt.Errorf("invalid checksum for archive entry: %q", name)
			}
		}
		members = append(members, sevenZipMember{name, fields["Method"], size, uint32(crc)})
		return nil
	}
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "----------" {
			inEntries = true
			continue
		}
		if !inEntries {
			if key, value, ok := strings.Cut(line, " = "); ok {
				headers[key] = value
			}
			continue
		}
		if line == "" {
			if err := addMember(); err != nil {
				return nil, err
			}
			clear(fields)
			continue
		}
		key, value, ok := strings.Cut(line, " = ")
		if !ok {
			return nil, errors.New("unexpected line in 7-Zip archive listing")
		}
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate field in 7-Zip archive listing: %s", key)
		}
		fields[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if err := addMember(); err != nil {
		return nil, err
	}
	switch strings.ToLower(headers["Type"]) {
	case "zip", "7z", "rar", "rar5":
	default:
		return nil, errors.New("7-Zip did not report a supported archive format")
	}
	if headers["Errors"] != "" {
		return nil, fmt.Errorf("7-Zip archive listing: %s", headers["Errors"])
	}
	if volumeCount > 1 || headers["Multivolume"] == "+" {
		count, _ := strconv.Atoi(headers["Volumes"])
		total, _ := strconv.ParseInt(headers["Total Physical Size"], 10, 64)
		if count != volumeCount || total != sourceBytes {
			return nil, fmt.Errorf("7-Zip found %d matching volumes, but the expected set contains %d", count, volumeCount)
		}
	}
	return members, nil
}

type sevenZipOutput struct {
	io.ReadCloser
	cmd    *exec.Cmd
	stderr *bytes.Buffer
	waited bool
}

func startSevenZip(ctx context.Context, executable string, args ...string) (*sevenZipOutput, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		stdout.Close()
		return nil, err
	}
	return &sevenZipOutput{ReadCloser: stdout, cmd: cmd, stderr: stderr}, nil
}

func (p *sevenZipOutput) Read(b []byte) (int, error) {
	n, err := p.ReadCloser.Read(b)
	if err == io.EOF && !p.waited {
		p.waited = true
		if result := p.cmd.Wait(); result != nil {
			err = fmt.Errorf("7-Zip: %w", result)
			if details := strings.TrimSpace(p.stderr.String()); details != "" {
				err = fmt.Errorf("%w: %s", err, details)
			}
		}
	}
	return n, err
}

func (p *sevenZipOutput) Close() error {
	err := p.ReadCloser.Close()
	if !p.waited {
		p.waited = true
		p.cmd.Process.Kill()
		p.cmd.Wait()
	}
	return err
}
