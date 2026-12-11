package exporter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrUnrecognizedOutput means the destination is neither empty nor a recognized export.
var ErrUnrecognizedOutput = errors.New("refusing to replace unrecognized scan output")

type File struct {
	Name  string
	Value any
}

type Writer func(path string, value any) error

func Publish(directory string, files []File) error {
	return PublishWithWriter(directory, files, WriteJSON)
}

func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func PublishWithWriter(directory string, files []File, writer Writer) error {
	directory = filepath.Clean(directory)
	parent, base := filepath.Dir(directory), filepath.Base(directory)
	if base == "." || base == string(filepath.Separator) || parent == directory {
		return fmt.Errorf("unsafe output directory %q", directory)
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create output parent: %w", err)
	}
	staging, err := os.MkdirTemp(parent, "."+base+"-staging-")
	if err != nil {
		return fmt.Errorf("create staged output: %w", err)
	}
	defer os.RemoveAll(staging)
	for _, file := range files {
		if filepath.Base(file.Name) != file.Name || file.Name == "." {
			return fmt.Errorf("unsafe output file name %q", file.Name)
		}
		if err := writer(filepath.Join(staging, file.Name), file.Value); err != nil {
			return fmt.Errorf("stage %s: %w", file.Name, err)
		}
	}
	if err := validateStagedOutput(staging, files); err != nil {
		return err
	}
	return replaceOutput(directory, staging, files, os.Rename)
}

func replaceOutput(directory, staging string, files []File, rename func(string, string) error) error {
	exists, err := checkPreviousOutput(directory, files)
	if err != nil {
		return err
	}
	backup := ""
	if exists {
		backup, err = reserveSiblingPath(filepath.Dir(directory), "."+filepath.Base(directory)+"-previous-")
		if err != nil {
			return err
		}
		if err := rename(directory, backup); err != nil {
			return fmt.Errorf("preserve previous output: %w", err)
		}
	}

	restore := func(err error) error {
		if backup != "" {
			if restoreErr := rename(backup, directory); restoreErr != nil {
				return fmt.Errorf("%w (restore previous output: %v)", err, restoreErr)
			}
		}
		return err
	}
	// Recheck the directory that was actually moved before replacing it.
	if backup != "" {
		if _, err := checkPreviousOutput(backup, files); err != nil {
			return restore(err)
		}
	}
	if err := rename(staging, directory); err != nil {
		return restore(fmt.Errorf("publish output: %w", err))
	}
	if backup != "" {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("remove previous output backup: %w", err)
		}
	}
	return nil
}

// checkPreviousOutput accepts empty destinations and complete generations with
// a supported scanner manifest and no files outside its known export set.
func checkPreviousOutput(directory string, files []File) (bool, error) {
	info, err := os.Lstat(directory)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect previous output: %w", err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("%w %q: not a directory", ErrUnrecognizedOutput, directory)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return false, fmt.Errorf("read previous output: %w", err)
	}
	if len(entries) == 0 {
		return true, nil
	}
	known := make(map[string]bool, len(files))
	for _, file := range files {
		known[file.Name] = true
	}
	// Older exports split character data or included a separate account file.
	// Their files qualify only when the previous manifest accounts for them.
	for _, name := range []string{"account.json", "characters.json", "character-progression.json", "equipment-loadouts.json"} {
		known[name] = true
	}
	present := make(map[string]bool, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !known[name] || !entry.Type().IsRegular() {
			return false, fmt.Errorf("%w %q: unexpected entry %q", ErrUnrecognizedOutput, directory, name)
		}
		present[name] = true
	}
	if !present["manifest.json"] {
		return false, fmt.Errorf("%w %q: missing scanner manifest", ErrUnrecognizedOutput, directory)
	}
	var manifest struct {
		Format  string   `json:"format"`
		Version int      `json:"formatVersion"`
		Files   []string `json:"files"`
	}
	manifestFile, err := os.Open(filepath.Join(directory, "manifest.json"))
	if err != nil {
		return false, fmt.Errorf("open previous output manifest: %w", err)
	}
	const manifestLimit = 64 << 10
	data, readErr := io.ReadAll(io.LimitReader(manifestFile, manifestLimit+1))
	if err := manifestFile.Close(); err != nil {
		return false, fmt.Errorf("close previous output manifest: %w", err)
	}
	if readErr != nil {
		return false, fmt.Errorf("read previous output manifest: %w", readErr)
	}
	if len(data) > manifestLimit || json.Unmarshal(data, &manifest) != nil ||
		manifest.Format != "nte-scan-output" || manifest.Version < 1 || manifest.Version > 3 {
		return false, fmt.Errorf("%w %q: invalid or unsupported scanner manifest", ErrUnrecognizedOutput, directory)
	}
	delete(present, "manifest.json")
	for _, name := range manifest.Files {
		if !present[name] {
			return false, fmt.Errorf("%w %q: invalid manifest file list", ErrUnrecognizedOutput, directory)
		}
		delete(present, name)
	}
	if len(manifest.Files) == 0 || len(present) != 0 {
		return false, fmt.Errorf("%w %q: manifest does not describe the export files", ErrUnrecognizedOutput, directory)
	}
	return true, nil
}

func validateStagedOutput(staging string, files []File) error {
	for _, file := range files {
		path := filepath.Join(staging, file.Name)
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("validate staged %s: %w", file.Name, err)
		}
		if !json.Valid(data) {
			return fmt.Errorf("validate staged %s: invalid JSON", file.Name)
		}
	}
	return nil
}

func reserveSiblingPath(parent, pattern string) (string, error) {
	path, err := os.MkdirTemp(parent, pattern)
	if err != nil {
		return "", fmt.Errorf("reserve previous output path: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("prepare previous output path: %w", err)
	}
	return path, nil
}
