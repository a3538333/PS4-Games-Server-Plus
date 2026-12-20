// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ps4server/internal/storage"
	"ps4server/internal/testpkg"
)

func requireSevenZip(t *testing.T) {
	t.Helper()
	_, cleanup, err := openSevenZip()
	if err != nil {
		t.Skip(err)
	}
	cleanup()
}

func TestArchiveScanResumesAndKeepsFailedSource(t *testing.T) {
	requireSevenZip(t)
	c, _ := fixture(t)
	mapping := &c.Mappings[0]
	mapping.AutoExtract = true
	root, err := filepath.EvalSymlinks(mapping.Path)
	if err != nil {
		t.Fatal(err)
	}
	pkg := testpkg.Build(map[string]any{"TITLE_ID": "CUSA54321"})
	good := filepath.Join(root, "bundle.zip")
	bad := filepath.Join(root, "unreadable.zip")
	writeZip := func(filename string, files map[string][]byte) {
		t.Helper()
		file, err := os.Create(filename)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		writer := zip.NewWriter(file)
		for name, data := range files {
			entry, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
	}
	writeZip(good, map[string][]byte{"nested/cached.pkg": pkg, "new.PKG": pkg, "notes.txt": []byte("ignore")})
	writeZip(bad, map[string][]byte{"broken.pkg": []byte("invalid")})
	engine, err := New(c)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate a stopped scan after the first member is verified and the next
	// member has only been partially written.
	stage, err := os.MkdirTemp(root, extractPrefix)
	if err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(stage, "cached.pkg")
	if err := os.WriteFile(cached, pkg, 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(cached, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "new.PKG"), []byte("partially written"), 0600); err != nil {
		t.Fatal(err)
	}
	archiveInfo, err := os.Stat(good)
	if err != nil {
		t.Fatal(err)
	}
	cachedInfo, err := os.Stat(cached)
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.OpenLibrary(c.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	err = saveArchiveCheckpoint(db, good, archiveCheckpoint{
		Source: stampArchive(archiveInfo), Stage: filepath.Base(stage),
		Files: map[string]archiveStamp{"cached.pkg": stampArchive(cachedInfo)},
	})
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Run(context.Background(), c, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(good); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("successful import kept the source: %v", err)
	}
	if _, err := os.Stat(bad); err != nil {
		t.Fatalf("failed import lost the source: %v", err)
	}
	if len(engine.Failures()) != 1 || len(engine.Snapshot()) != 3 {
		t.Fatal(engine.Failures(), engine.Status())
	}
	output := good + ".pkgs"
	files, err := os.ReadDir(output)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected only the two PKGs: %v %v", files, err)
	}
	if info, err := os.Stat(filepath.Join(output, "cached.pkg")); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("completed member was not reused: %v %v", info, err)
	}
}

func TestRARVolumesAndCheatFiles(t *testing.T) {
	requireSevenZip(t)
	for _, names := range [][2]string{{"Game v1.02.part01.rar", "GAME V1.02.PART02.RAR"}, {"legacy.rar", "legacy.r00"}} {
		t.Run(names[0], func(t *testing.T) {
			c, _ := fixture(t)
			mapping := &c.Mappings[0]
			mapping.AutoExtract = true
			root := mapping.Path
			pkg := testpkg.Build(nil)
			first := filepath.Join(root, names[0])
			second := filepath.Join(root, names[1])
			var flags uint16 = 1 // multivolume archive
			if numberedRAR.MatchString(names[0]) {
				flags |= 0x10
			}

			cut := len(pkg) / 2
			part1 := rarFixture(flags, true, rarFixtureFile("game.pkg", pkg[:cut], pkg, 2))
			part2 := rarFixture(flags, false, rarFixtureFile("game.pkg", pkg[cut:], pkg, 1))
			if err := os.WriteFile(first, part1, 0600); err != nil {
				t.Fatal(err)
			}
			e, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.Run(context.Background(), c, false); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(first); err != nil || len(e.Failures()) != 1 {
				t.Fatal("missing volume did not leave the source and record a failure", err, e.Failures())
			}
			if err := os.WriteFile(second, part2, 0600); err != nil {
				t.Fatal(err)
			}
			cheats := filepath.Join(root, "cheats.rar")
			entries := make([][]byte, 0, 4)
			for _, name := range []string{"CUSA12345.json", "CUSA12345.shn", "CUSA12345.mc4", "instructions.txt"} {
				data := []byte("{}")
				entries = append(entries, rarFixtureFile(name, data, data, 0))
			}
			if err := os.WriteFile(cheats, rarFixture(0, false, entries...), 0600); err != nil {
				t.Fatal(err)
			}
			if err := e.Run(context.Background(), c, false); err != nil {
				t.Fatal(err)
			}
			if len(e.Failures()) != 0 || len(e.Snapshot()) != 2 {
				t.Fatal(e.Failures(), e.Status())
			}
			got, err := os.ReadFile(filepath.Join(first+".pkgs", "game.pkg"))
			if err != nil || !bytes.Equal(got, pkg) {
				t.Fatal("package was not reconstructed across volumes", err)
			}
			for _, source := range []string{first, second, cheats} {
				if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("verified source was not cleaned up", source, err)
				}
			}
			files, err := os.ReadDir(cheats + ".pkgs")
			if err != nil || len(files) != 3 {
				t.Fatal("cheat-only archive did not preserve the three supported files", files, err)
			}
		})
	}
}

// RAR 4 stored blocks avoid requiring an external archive encoder in tests.
func rarFixtureHeader(kind byte, flags uint16, body []byte) []byte {
	header := []byte{0, 0, kind}
	header = binary.LittleEndian.AppendUint16(header, flags)
	header = binary.LittleEndian.AppendUint16(header, uint16(7+len(body)))
	header = append(header, body...)
	binary.LittleEndian.PutUint16(header, uint16(crc32.ChecksumIEEE(header[2:])))
	return header
}

func rarFixture(flags uint16, more bool, entries ...[]byte) []byte {
	archive := []byte("Rar!\x1a\x07\x00")
	archive = append(archive, rarFixtureHeader(0x73, flags, make([]byte, 6))...)
	for _, entry := range entries {
		archive = append(archive, entry...)
	}
	var end uint16
	if more {
		end = 1
	}
	return append(archive, rarFixtureHeader(0x7b, end, nil)...)
}

func rarFixtureFile(name string, data, full []byte, flags uint16) []byte {
	le := binary.LittleEndian
	body := le.AppendUint32(nil, uint32(len(data)))
	body = le.AppendUint32(body, uint32(len(full)))
	body = append(body, 2)
	checksum := crc32.ChecksumIEEE(full)
	if flags&2 != 0 {
		checksum = crc32.ChecksumIEEE(data)
	}
	body = le.AppendUint32(body, checksum)
	body = le.AppendUint32(body, 0x54210000)
	body = append(body, 20, 0x30)
	body = le.AppendUint16(body, uint16(len(name)))
	body = le.AppendUint32(body, 0x20)
	body = append(body, name...)
	return append(rarFixtureHeader(0x74, flags|0x8000, body), data...)
}
