package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// openFileExts are the extensions File -> Open File routes (loadFileByPath).
// A .zip is opened by extracting the first of these it holds.
var openFileExts = []string{".tap", ".tzx", ".z80", ".sna", ".szx", ".rzx", ".nex", ".p", ".81", ".o", ".80", ".opd"}

// maxArchiveEntry caps the size of a file taken out of an archive. The
// largest thing Open File loads is a .nex, a few MB at most; the cap stops a
// hostile archive filling the disk.
const maxArchiveEntry = 32 << 20

// archiveExtractDir makes the folder a file opened from the archive at
// zipPath is extracted into: a fresh private folder under the system temp
// directory for each open, so two archives of the same name never share one
// and the path cannot be prepared by anyone else.
func archiveExtractDir(zipPath string) (string, error) {
	base := filepath.Base(zipPath)
	return os.MkdirTemp("", "zx_go-"+strings.TrimSuffix(base, filepath.Ext(base))+"-")
}

// extractLoadable copies the first loadable file in the zip at zipPath into
// destDir and returns its path. "First" is by name, case ignored, so side A
// is chosen before side B and disk 1 before disk 2. Folders inside the
// archive are ignored: only the file's base name is used, so no entry can be
// written outside destDir.
func extractLoadable(zipPath, destDir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open archive: %w", err)
	}
	defer func() { _ = zr.Close() }()

	var candidates []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		for _, want := range openFileExts {
			if ext == want {
				candidates = append(candidates, f)
				break
			}
		}
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("%s holds nothing zx_go can open (looked for %s)",
			filepath.Base(zipPath), strings.Join(openFileExts, " "))
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return strings.ToLower(filepath.Base(candidates[i].Name)) < strings.ToLower(filepath.Base(candidates[j].Name))
	})
	f := candidates[0]
	if f.UncompressedSize64 > maxArchiveEntry {
		return "", fmt.Errorf("%s in the archive is %d bytes, larger than any file zx_go opens", f.Name, f.UncompressedSize64)
	}

	rc, err := f.Open()
	if err != nil {
		return "", fmt.Errorf("read %s from archive: %w", f.Name, err)
	}
	defer func() { _ = rc.Close() }()
	// The header's size is the archive's claim; the limit holds whatever the
	// stream actually inflates to.
	data, err := io.ReadAll(io.LimitReader(rc, maxArchiveEntry+1))
	if err != nil {
		return "", fmt.Errorf("read %s from archive: %w", f.Name, err)
	}
	if len(data) > maxArchiveEntry {
		return "", fmt.Errorf("%s in the archive is larger than any file zx_go opens", f.Name)
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", destDir, err)
	}
	out := filepath.Join(destDir, filepath.Base(filepath.FromSlash(f.Name)))
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", out, err)
	}
	return out, nil
}
