package main

import (
	"embed"
	"os"
	"path/filepath"
)

// Fichiers de l'identité Luna, embarqués dans l'installeur et copiés dans le
// nouveau système.
//
//go:embed branding/backgrounds branding/grub/theme.txt branding/fastfetch/config.jsonc
var brandFS embed.FS

const (
	wallpaperPath = "/usr/share/backgrounds/luna/wallpaper.jpg"
	loginPath     = "/usr/share/backgrounds/luna/login.jpg"
)

// Fichiers copiés tels quels : source embarquée -> destination dans le système.
var brandFiles = [][2]string{
	{"branding/backgrounds/wallpaper.jpg", wallpaperPath},
	{"branding/backgrounds/login.jpg", loginPath},
	{"branding/backgrounds/grub.png", "/boot/grub/themes/luna/background.png"},
	{"branding/grub/theme.txt", "/boot/grub/themes/luna/theme.txt"},
	{"branding/logo.txt", "/usr/share/luna/logo.txt"},
	{"branding/fastfetch/config.jsonc", "/etc/fastfetch/config.jsonc"},
}

// Fichiers de configuration écrits par l'installeur. Aucun n'appartient à un
// paquet, donc pacman ne signale pas de conflit quand le bureau arrive ensuite.
var brandConfigs = map[string]string{
	// GNOME, Cinnamon, MATE : fond d'écran par défaut via dconf.
	"/etc/dconf/profile/user": "user-db:user\nsystem-db:local\n",
	"/etc/dconf/db/local.d/00-luna": "[org/gnome/desktop/background]\npicture-uri='file://" + wallpaperPath + "'\npicture-uri-dark='file://" + wallpaperPath + "'\n\n" +
		"[org/gnome/desktop/screensaver]\npicture-uri='file://" + loginPath + "'\n\n" +
		"[org/cinnamon/desktop/background]\npicture-uri='file://" + wallpaperPath + "'\n\n" +
		"[org/mate/background]\npicture-filename='" + wallpaperPath + "'\n",
	// sway : ce fichier est lu après la configuration par défaut.
	"/etc/sway/config.d/luna-wallpaper.conf": "output * bg " + wallpaperPath + " fill\n",
	"/etc/sway/config.d/luna-network.conf":   "exec nm-applet --indicator\n",
	// KDE Plasma : script exécuté une fois par utilisateur au premier lancement.
	"/usr/share/plasma/shells/org.kde.plasma.desktop/contents/updates/luna-wallpaper.js": `var all = desktops();
for (var i = 0; i < all.length; i++) {
    all[i].wallpaperPlugin = "org.kde.image";
    all[i].currentConfigGroup = ["Wallpaper", "org.kde.image", "General"];
    all[i].writeConfig("Image", "file://` + wallpaperPath + `");
}
`,
	// XFCE et LXQt : script lancé à l'ouverture de session, une fois par utilisateur.
	"/etc/xdg/autostart/luna-wallpaper.desktop": "[Desktop Entry]\nType=Application\nName=Luna wallpaper\nExec=sh /usr/share/luna/set-wallpaper\nOnlyShowIn=XFCE;LXQt;\nNoDisplay=true\n",
	"/usr/share/luna/set-wallpaper": `#!/bin/sh
# Applique le fond d'écran Luna une seule fois par utilisateur (XFCE, LXQt).
WP=` + wallpaperPath + `
MARK="${XDG_CONFIG_HOME:-$HOME/.config}/luna-wallpaper-set"
[ -f "$MARK" ] && exit 0
case "$XDG_CURRENT_DESKTOP" in
  *XFCE*)
    # Les réglages par écran n'existent qu'une fois le bureau démarré.
    i=0
    props=""
    while [ $i -lt 15 ]; do
      props=$(xfconf-query -c xfce4-desktop -l 2>/dev/null | grep '/last-image$')
      [ -n "$props" ] && break
      sleep 1
      i=$((i + 1))
    done
    [ -n "$props" ] || exit 0
    for p in $props; do xfconf-query -c xfce4-desktop -p "$p" -s "$WP"; done
    ;;
  *LXQt*) pcmanfm-qt --set-wallpaper "$WP" --wallpaper-mode=zoom ;;
  *) exit 0 ;;
esac
mkdir -p "$(dirname "$MARK")"
touch "$MARK"
`,
	// SDDM (écran de connexion de Plasma) : thème breeze avec l'image Luna.
	"/etc/sddm.conf.d/luna.conf":                    "[Theme]\nCurrent=breeze\n",
	"/usr/share/sddm/themes/breeze/theme.conf.user": "[General]\nbackground=" + loginPath + "\n",
}

// installBranding copie l'identité Luna sous root (normalement /mnt).
func installBranding(root string) error {
	write := func(dst string, data []byte) error {
		p := filepath.Join(root, dst)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0644)
	}
	for _, f := range brandFiles {
		var data []byte
		var err error
		if f[0] == "branding/logo.txt" {
			data = []byte(logo)
		} else if data, err = brandFS.ReadFile(f[0]); err != nil {
			return err
		}
		if err := write(f[1], data); err != nil {
			return err
		}
	}
	for dst, content := range brandConfigs {
		if err := write(dst, []byte(content)); err != nil {
			return err
		}
	}
	return nil
}
