package exporter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func scanFiles(generation string) []File {
	return []File{
		{Name: "equipment.json", Value: generation},
		{Name: "manifest.json", Value: map[string]any{
			"format": "nte-scan-output", "formatVersion": 3, "files": []string{"equipment.json"},
		}},
	}
}

func TestPublishRefusesUnrecognizedOutput(t *testing.T) {
	for _, withExport := range []bool{false, true} {
		directory := t.TempDir()
		if withExport {
			if err := Publish(directory, scanFiles("old")); err != nil {
				t.Fatal(err)
			}
		}
		marker := filepath.Join(directory, "personal.txt")
		if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Publish(directory, scanFiles("new")); !errors.Is(err, ErrUnrecognizedOutput) {
			t.Fatalf("expected refusal to replace an unrelated file, got %v", err)
		}
		if data, err := os.ReadFile(marker); err != nil || string(data) != "keep" {
			t.Fatalf("unrelated file changed: %q, %v", data, err)
		}
		if withExport {
			assertExportGeneration(t, directory, "\"old\"\n")
		}
	}
}

func TestPublishRequiresRecognizableManifestForKnownFiles(t *testing.T) {
	for _, manifest := range []string{"", `{"format":"other","formatVersion":3,"files":["equipment.json"]}`, `{"format":"nte-scan-output","formatVersion":3,"files":["missing.json"]}`} {
		directory := t.TempDir()
		if err := WriteJSON(filepath.Join(directory, "equipment.json"), "old"); err != nil {
			t.Fatal(err)
		}
		if manifest != "" {
			if err := os.WriteFile(filepath.Join(directory, "manifest.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := Publish(directory, scanFiles("new")); !errors.Is(err, ErrUnrecognizedOutput) {
			t.Fatalf("expected refusal for manifest %q, got %v", manifest, err)
		}
		assertExportGeneration(t, directory, "\"old\"\n")
	}
}

func TestPublishUpdatesRecognizedOutput(t *testing.T) {
	directory := t.TempDir()
	for _, generation := range []string{"old", "new"} {
		if err := Publish(directory, scanFiles(generation)); err != nil {
			t.Fatal(err)
		}
		assertExportGeneration(t, directory, "\""+generation+"\"\n")
	}
}

func TestReplaceOutputRestoresPreviousGenerationWhenCommitFails(t *testing.T) {
	parent := t.TempDir()
	directory, staging := filepath.Join(parent, "export"), filepath.Join(parent, "staging")
	if err := Publish(directory, scanFiles("old")); err != nil {
		t.Fatal(err)
	}
	if err := Publish(staging, scanFiles("new")); err != nil {
		t.Fatal(err)
	}
	err := replaceOutput(directory, staging, scanFiles("new"), func(from, to string) error {
		if from == staging {
			return os.ErrPermission
		}
		return os.Rename(from, to)
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("commit error = %v, want permission failure", err)
	}
	assertExportGeneration(t, directory, "\"old\"\n")
}

func assertExportGeneration(t *testing.T, directory, expected string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(directory, "equipment.json"))
	if err != nil || string(got) != expected {
		t.Fatalf("export generation = %q, %v; want %q", got, err, expected)
	}
}

func TestPublishPreservesPreviousGenerationWhenStagingFails(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "scan-output")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(directory, "previous.json")
	if err := os.WriteFile(marker, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := PublishWithWriter(directory, []File{{Name: "next.json", Value: map[string]bool{"ok": true}}}, func(string, any) error { return os.ErrPermission })
	if err == nil {
		t.Fatal("staging failure was ignored")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("previous generation was not preserved: %v", err)
	}
}

func TestPublishRejectsInvalidJSON(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "scan-output")
	err := PublishWithWriter(directory, []File{{Name: "invalid.json"}}, func(path string, _ any) error {
		return os.WriteFile(path, []byte("invalid"), 0o644)
	})
	if err == nil {
		t.Fatal("invalid JSON was published")
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("output exists after invalid staging: %v", err)
	}
}
