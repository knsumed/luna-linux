package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Le script de fond d'écran XFCE/LXQt doit être du sh valide.
func TestWallpaperScriptSyntax(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.sh")
	os.WriteFile(p, []byte(brandConfigs["/usr/share/luna/set-wallpaper"]), 0644)
	if out, err := exec.Command("sh", "-n", p).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
