package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Vérifie que tous les fichiers de l'identité Luna sont bien embarqués et copiés.
func TestInstallBranding(t *testing.T) {
	root := t.TempDir()
	if err := installBranding(root); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range brandFiles {
		st, err := os.Stat(filepath.Join(root, f[1]))
		if err != nil || st.Size() == 0 {
			t.Errorf("%s: missing or empty", f[1])
		}
		n++
	}
	for dst := range brandConfigs {
		if _, err := os.Stat(filepath.Join(root, dst)); err != nil {
			t.Errorf("%s: missing", dst)
		}
		n++
	}
	t.Logf("%d files written", n)
}
