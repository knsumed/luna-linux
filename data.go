package main

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Desktop struct {
	ID, Label, Desc string
	Pkgs            string
	X11, WM         bool
}

var desktops = []Desktop{
	{"plasma", "KDE Plasma", "Full modern desktop, highly configurable. Wayland.", "plasma-desktop plasma-nm konsole dolphin", false, false},
	{"gnome", "GNOME", "Full, clean desktop. Wayland.", "gnome", false, false},
	{"xfce", "XFCE", "Light, classic desktop. X11.", "xfce4 xfce4-goodies network-manager-applet", true, false},
	{"lxqt network-manager-applet", "LXQt", "Very light Qt desktop. X11.", "lxqt", true, false},
	{"cinnamon network-manager-applet", "Cinnamon", "Classic desktop, Windows-like. X11.", "cinnamon", true, false},
	{"mate", "MATE", "Traditional, light desktop. X11.", "mate mate-extra network-manager-applet", true, false},
	{"i3", "i3", "Simple, popular tiling WM. X11.", "i3-wm i3status dmenu feh network-manager-applet", true, true},
	{"bspwm", "bspwm", "Minimal tiling WM driven by sxhkd. X11.", "bspwm sxhkd dmenu feh network-manager-applet", true, true},
	{"sway", "sway", "i3-compatible tiling WM. Wayland.", "sway swaybg waybar wofi foot network-manager-applet", false, true},
	{"hyprland", "Hyprland", "Animated, modern tiling WM. Wayland.", "hyprland waybar wofi kitty swaybg network-manager-applet", false, true},
}

func selectedDesktops(c *Config) []Desktop {
	var out []Desktop
	for _, d := range desktops {
		if c.Desktops[d.ID] {
			out = append(out, d)
		}
	}
	return out
}

// displayManager choisit le gestionnaire de connexion adapté aux bureaux cochés.
func displayManager(c *Config) string {
	sel := selectedDesktops(c)
	if len(sel) == 0 {
		return ""
	}
	if c.Desktops["plasma"] {
		return "sddm"
	}
	if c.Desktops["gnome"] {
		return "gdm"
	}
	for _, d := range sel {
		if !d.WM {
			return "lightdm"
		}
	}
	return "ly"
}

// Country : une seule langue, un seul clavier et un seul fuseau par pays.
type Country struct{ Name, Language, Locale, Keymap, Timezone string }

var countries = []Country{
	{"Algeria", "Arabic", "ar_DZ", "fr", "Africa/Algiers"},
	{"Argentina", "Spanish", "es_AR", "la-latin1", "America/Argentina/Buenos_Aires"},
	{"Australia", "English", "en_AU", "us", "Australia/Sydney"},
	{"Austria", "German", "de_AT", "de", "Europe/Vienna"},
	{"Belarus", "Belarusian", "be_BY", "by", "Europe/Minsk"},
	{"Belgium", "Dutch", "nl_BE", "be-latin1", "Europe/Brussels"},
	{"Brazil", "Portuguese", "pt_BR", "br-abnt2", "America/Sao_Paulo"},
	{"Bulgaria", "Bulgarian", "bg_BG", "bg_bds-utf8", "Europe/Sofia"},
	{"Canada", "English", "en_CA", "us", "America/Toronto"},
	{"Chile", "Spanish", "es_CL", "la-latin1", "America/Santiago"},
	{"China", "Chinese", "zh_CN", "us", "Asia/Shanghai"},
	{"Colombia", "Spanish", "es_CO", "la-latin1", "America/Bogota"},
	{"Croatia", "Croatian", "hr_HR", "croat", "Europe/Zagreb"},
	{"Czechia", "Czech", "cs_CZ", "cz", "Europe/Prague"},
	{"Denmark", "Danish", "da_DK", "dk", "Europe/Copenhagen"},
	{"Egypt", "Arabic", "ar_EG", "us", "Africa/Cairo"},
	{"Estonia", "Estonian", "et_EE", "et", "Europe/Tallinn"},
	{"Finland", "Finnish", "fi_FI", "fi", "Europe/Helsinki"},
	{"France", "French", "fr_FR", "fr", "Europe/Paris"},
	{"Germany", "German", "de_DE", "de", "Europe/Berlin"},
	{"Greece", "Greek", "el_GR", "gr", "Europe/Athens"},
	{"Hungary", "Hungarian", "hu_HU", "hu", "Europe/Budapest"},
	{"Iceland", "Icelandic", "is_IS", "is-latin1", "Atlantic/Reykjavik"},
	{"India", "English", "en_IN", "us", "Asia/Kolkata"},
	{"Indonesia", "Indonesian", "id_ID", "us", "Asia/Jakarta"},
	{"Ireland", "English", "en_IE", "ie", "Europe/Dublin"},
	{"Israel", "Hebrew", "he_IL", "il", "Asia/Jerusalem"},
	{"Italy", "Italian", "it_IT", "it", "Europe/Rome"},
	{"Japan", "Japanese", "ja_JP", "jp106", "Asia/Tokyo"},
	{"Latvia", "Latvian", "lv_LV", "lv", "Europe/Riga"},
	{"Lithuania", "Lithuanian", "lt_LT", "lt", "Europe/Vilnius"},
	{"Luxembourg", "French", "fr_LU", "fr", "Europe/Luxembourg"},
	{"Mexico", "Spanish", "es_MX", "la-latin1", "America/Mexico_City"},
	{"Morocco", "Arabic", "ar_MA", "fr", "Africa/Casablanca"},
	{"Netherlands", "Dutch", "nl_NL", "nl", "Europe/Amsterdam"},
	{"New Zealand", "English", "en_NZ", "us", "Pacific/Auckland"},
	{"Norway", "Norwegian", "nb_NO", "no", "Europe/Oslo"},
	{"Pakistan", "Urdu", "ur_PK", "us", "Asia/Karachi"},
	{"Peru", "Spanish", "es_PE", "la-latin1", "America/Lima"},
	{"Philippines", "English", "en_PH", "us", "Asia/Manila"},
	{"Poland", "Polish", "pl_PL", "pl", "Europe/Warsaw"},
	{"Portugal", "Portuguese", "pt_PT", "pt-latin1", "Europe/Lisbon"},
	{"Romania", "Romanian", "ro_RO", "ro", "Europe/Bucharest"},
	{"Russia", "Russian", "ru_RU", "ru", "Europe/Moscow"},
	{"Saudi Arabia", "Arabic", "ar_SA", "us", "Asia/Riyadh"},
	{"Serbia", "Serbian", "sr_RS", "sr-latin", "Europe/Belgrade"},
	{"Slovakia", "Slovak", "sk_SK", "sk-qwerty", "Europe/Bratislava"},
	{"Slovenia", "Slovenian", "sl_SI", "slovene", "Europe/Ljubljana"},
	{"South Africa", "English", "en_ZA", "us", "Africa/Johannesburg"},
	{"South Korea", "Korean", "ko_KR", "us", "Asia/Seoul"},
	{"Spain", "Spanish", "es_ES", "es", "Europe/Madrid"},
	{"Sweden", "Swedish", "sv_SE", "se-lat6", "Europe/Stockholm"},
	{"Switzerland", "German", "de_CH", "de_CH-latin1", "Europe/Zurich"},
	{"Thailand", "Thai", "th_TH", "us", "Asia/Bangkok"},
	{"Tunisia", "Arabic", "ar_TN", "fr", "Africa/Tunis"},
	{"Turkey", "Turkish", "tr_TR", "trq", "Europe/Istanbul"},
	{"Ukraine", "Ukrainian", "uk_UA", "ua", "Europe/Kyiv"},
	{"United Kingdom", "English", "en_GB", "uk", "Europe/London"},
	{"United States", "English", "en_US", "us", "America/New_York"},
	{"Vietnam", "Vietnamese", "vi_VN", "us", "Asia/Ho_Chi_Minh"},
}

type Disk struct{ Path, Size, Model string }

func run(name string, args ...string) (string, error) {
	b, err := exec.Command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

// listDisks renvoie les disques où Luna peut s'installer : pas de lecteur
// optique ni de disquette, pas de disque en lecture seule ou de moins de 4 Go,
// et pas la clé USB depuis laquelle le live a démarré.
func listDisks() []Disk {
	if demo {
		return []Disk{{"/dev/nvme0n1", "931.5G", "WD_BLACK SN770 1TB"}, {"/dev/sda", "465.8G", "Samsung SSD 870 EVO"}, {"/dev/sdb", "28.9G", "USB Flash Drive"}}
	}
	bootDisk := ""
	if src, err := run("findmnt", "-no", "SOURCE", "/run/artix/bootmnt"); err == nil && src != "" {
		if pk, err := run("lsblk", "-no", "PKNAME", src); err == nil && pk != "" {
			bootDisk = "/dev/" + strings.TrimSpace(strings.Split(pk, "\n")[0])
		} else {
			bootDisk = src
		}
	}
	out, _ := run("lsblk", "-dnbP", "-o", "PATH,SIZE,TYPE,RO,MODEL")
	var disks []Disk
	for _, l := range strings.Split(out, "\n") {
		f := parsePairs(l)
		size, _ := strconv.ParseInt(f["SIZE"], 10, 64)
		name := strings.TrimPrefix(f["PATH"], "/dev/")
		if f["TYPE"] != "disk" || f["RO"] == "1" || size < 4<<30 || f["PATH"] == bootDisk ||
			strings.HasPrefix(name, "fd") || strings.HasPrefix(name, "zram") {
			continue
		}
		disks = append(disks, Disk{f["PATH"], humanSize(size), f["MODEL"]})
	}
	return disks
}

func humanSize(b int64) string {
	v, units := float64(b), []string{"B", "K", "M", "G", "T"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return strconv.FormatFloat(v, 'f', 1, 64) + units[i]
}

func listParts(disk string) []Disk {
	if demo {
		p := partName(disk, 1)
		return []Disk{{p, "1G", "vfat"}, {partName(disk, 2), "200G", "ext4"}, {partName(disk, 3), "264.8G", ""}}
	}
	out, _ := run("lsblk", "-nP", "-o", "PATH,SIZE,TYPE,FSTYPE", disk)
	var parts []Disk
	for _, l := range strings.Split(out, "\n") {
		f := parsePairs(l)
		if f["TYPE"] == "part" {
			parts = append(parts, Disk{f["PATH"], f["SIZE"], f["FSTYPE"]})
		}
	}
	return parts
}

// parsePairs lit une ligne KEY="value" KEY="value" de lsblk -P.
func parsePairs(l string) map[string]string {
	m := map[string]string{}
	for l != "" {
		eq := strings.Index(l, "=\"")
		if eq < 0 {
			break
		}
		key := strings.TrimSpace(l[:eq])
		rest := l[eq+2:]
		end := strings.Index(rest, "\"")
		if end < 0 {
			break
		}
		m[key] = rest[:end]
		l = rest[end+1:]
	}
	return m
}

// partName : /dev/sda + 1 -> /dev/sda1 ; /dev/nvme0n1 + 1 -> /dev/nvme0n1p1.
func partName(disk string, n int) string {
	last := disk[len(disk)-1]
	s := string(rune('0' + n))
	if last >= '0' && last <= '9' {
		return disk + "p" + s
	}
	return disk + s
}

func isUEFI() bool {
	if demo {
		return true
	}
	_, err := os.Stat("/sys/firmware/efi")
	return err == nil
}

var demoOnline bool

func online() bool {
	if demo {
		return demoOnline
	}
	if _, err := run("ping", "-c1", "-W3", "artixlinux.org"); err == nil {
		return true
	}
	// Certains réseaux bloquent le ping : essayer une connexion HTTPS.
	c, err := net.DialTimeout("tcp", "artixlinux.org:443", 5*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

type Wifi struct{ SSID, Signal, Security string }

func scanWifi() []Wifi {
	if demo {
		return []Wifi{{"Livebox-A4F2", "82", "WPA2"}, {"Freebox-5G", "64", "WPA2"}, {"Cafe du coin", "41", ""}}
	}
	out, _ := run("nmcli", "-t", "-f", "SSID,SIGNAL,SECURITY", "dev", "wifi", "list", "--rescan", "yes")
	var nets []Wifi
	seen := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(strings.ReplaceAll(l, `\:`, "\x00"), ":")
		if len(f) < 3 || f[0] == "" {
			continue
		}
		ssid := strings.ReplaceAll(f[0], "\x00", ":")
		if !seen[ssid] {
			seen[ssid] = true
			nets = append(nets, Wifi{ssid, f[1], f[2]})
		}
	}
	return nets
}

func connectWifi(ssid, pass string) error {
	if demo {
		demoOnline = true
		return nil
	}
	args := []string{"dev", "wifi", "connect", ssid}
	if pass != "" {
		args = append(args, "password", pass)
	}
	_, err := run("nmcli", args...)
	return err
}
