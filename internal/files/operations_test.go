package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEditLines(t *testing.T) {
	editor := filepath.Join(t.TempDir(), "editor")
	script := "#!/bin/sh\nsed -i '/Permis/d' \"$1\"\n"
	if err := os.WriteFile(editor, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", editor)

	lines := []string{"20251012220022 - Tips permis", "20260719134810 - Permis feux", "20261127193649 - Moustiquaire"}
	got, err := EditLines(lines)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"20251012220022 - Tips permis", "20261127193649 - Moustiquaire"}
	if !slices.Equal(got, want) {
		t.Errorf("EditLines() = %v, want %v", got, want)
	}
}
