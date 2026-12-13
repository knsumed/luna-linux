package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func countryIndex(match func(c Country) bool) int {
	for i, c := range countries {
		if match(c) {
			return i
		}
	}
	return 0
}

func pickLanguage(u *UI) {
	items := make([]Item, len(countries))
	for i, c := range countries {
		items[i] = Item{Label: fmt.Sprintf("%s (%s)", c.Language, c.Name),
			Desc: fmt.Sprintf("Locale %s.UTF-8. Also sets keyboard to %s and timezone to %s; you can change them afterwards.", c.Locale, c.Keymap, c.Timezone)}
	}
	cur := countryIndex(func(c Country) bool { return c.Locale == u.cfg.Locale })
	if i, ok := u.choose("Language", items, cur, nil); ok {
		c := countries[i]
		u.cfg.Locale, u.cfg.Keymap, u.cfg.Timezone = c.Locale, c.Keymap, c.Timezone
		applyKeymap(u)
	}
}

func applyKeymap(u *UI) {
	if !u.dry {
		run("loadkeys", u.cfg.Keymap)
	}
}

func pickKeyboard(u *UI) {
	items := make([]Item, len(countries))
	for i, c := range countries {
		items[i] = Item{Label: fmt.Sprintf("%s (%s)", c.Name, c.Keymap), Desc: "Console keymap: " + c.Keymap + ". Applied immediately."}
	}
	cur := countryIndex(func(c Country) bool { return c.Keymap == u.cfg.Keymap && c.Locale == u.cfg.Locale })
	if countries[cur].Keymap != u.cfg.Keymap {
		cur = countryIndex(func(c Country) bool { return c.Keymap == u.cfg.Keymap })
	}
	if i, ok := u.choose("Keyboard layout", items, cur, nil); ok {
		u.cfg.Keymap = countries[i].Keymap
		applyKeymap(u)
	}
}

func pickTimezone(u *UI) {
	items := make([]Item, len(countries))
	for i, c := range countries {
		items[i] = Item{Label: fmt.Sprintf("%s (%s)", c.Name, c.Timezone), Desc: "Timezone: " + c.Timezone}
	}
	cur := countryIndex(func(c Country) bool { return c.Timezone == u.cfg.Timezone })
	if i, ok := u.choose("Timezone", items, cur, nil); ok {
		u.cfg.Timezone = countries[i].Timezone
	}
}

var isOnline bool

func pickInternet(u *UI) {
	for {
		u.busy("Internet connection", "Checking connection...")
		isOnline = online()
		status := "Status: offline. Plug in a cable or pick a Wi-Fi network."
		if isOnline {
			status = "Status: connected."
		}
		items := []Item{
			{Label: "Check again", Desc: status},
			{Label: "Connect to Wi-Fi", Desc: status},
			{Label: "Back", Desc: status},
		}
		i, ok := u.choose("Internet connection", items, 0, nil)
		if !ok || i == 2 {
			return
		}
		if i == 1 {
			u.busy("Wi-Fi", "Scanning networks...")
			nets := scanWifi()
			if len(nets) == 0 {
				u.message("Wi-Fi", "No Wi-Fi network found.", true)
				continue
			}
			wi := make([]Item, len(nets))
			for j, n := range nets {
				sec := n.Security
				if sec == "" {
					sec = "open"
				}
				wi[j] = Item{Label: n.SSID, Desc: fmt.Sprintf("Signal %s%%, %s", n.Signal, sec)}
			}
			j, ok := u.choose("Wi-Fi", wi, 0, nil)
			if !ok {
				continue
			}
			pass := ""
			if nets[j].Security != "" {
				if pass, ok = u.input("Wi-Fi", "Password for "+nets[j].SSID+":", "", true, nil); !ok {
					continue
				}
			}
			u.busy("Wi-Fi", "Connecting to "+nets[j].SSID+"...")
			if err := connectWifi(nets[j].SSID, pass); err != nil {
				u.message("Wi-Fi", "Connection failed. Check the password and try again.", true)
			}
		}
	}
}

func pickDisk(u *UI) {
	disks := listDisks()
	if len(disks) == 0 {
		u.message("Disk", "No disk found.", true)
		return
	}
	items := make([]Item, len(disks))
	cur := 0
	for i, d := range disks {
		items[i] = Item{Label: fmt.Sprintf("%-14s %8s  %s", d.Path, d.Size, d.Model), Desc: "Nothing is written until you confirm on the summary screen."}
		if d.Path == u.cfg.Disk {
			cur = i
		}
	}
	i, ok := u.choose("Disk", items, cur, nil)
	if !ok {
		return
	}
	disk := disks[i].Path
	modes := []Item{
		{Label: "Automatic (erase the whole disk)", Desc: "Luna erases " + disk + " and creates the partitions for you. Recommended."},
		{Label: "Manual", Desc: "Opens cfdisk so you can edit the partitions, then you pick where Luna goes."},
	}
	m, ok := u.choose("Disk: "+disk, modes, 0, nil)
	if !ok {
		return
	}
	if m == 0 {
		u.cfg.Disk, u.cfg.DiskMode, u.cfg.RootPart, u.cfg.EFIPart = disk, "auto", "", ""
		return
	}
	if !u.dry {
		u.s.Suspend()
		c := exec.Command("cfdisk", disk)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		c.Run()
		u.s.Resume()
	}
	parts := listParts(disk)
	if len(parts) == 0 {
		u.message("Disk", "No partition found on "+disk+".", true)
		return
	}
	pi := make([]Item, len(parts))
	for k, p := range parts {
		fs := p.Model
		if fs == "" {
			fs = "empty"
		}
		pi[k] = Item{Label: fmt.Sprintf("%-16s %8s  %s", p.Path, p.Size, fs)}
	}
	for k := range pi {
		pi[k].Desc = "This partition will be formatted as ext4 and used for the system (/)."
	}
	r, ok := u.choose("Root partition", pi, 0, nil)
	if !ok {
		return
	}
	efi := ""
	if isUEFI() {
		for k := range pi {
			pi[k].Desc = "EFI system partition, mounted on /boot. Formatted only if it is not FAT32 yet."
		}
		e, ok := u.choose("EFI partition", pi, 0, nil)
		if !ok {
			return
		}
		if e == r {
			u.message("Disk", "The EFI partition and the root partition must be different.", true)
			return
		}
		efi = parts[e].Path
	}
	u.cfg.Disk, u.cfg.DiskMode, u.cfg.RootPart, u.cfg.EFIPart = disk, "manual", parts[r].Path, efi
}

// askPassword demande un mot de passe deux fois.
func askPassword(u *UI, title, prompt string) (string, bool) {
	p1, ok := u.input(title, prompt, "", true, func(s string) string {
		if s == "" {
			return "The password cannot be empty."
		}
		return ""
	})
	if !ok {
		return "", false
	}
	p2, ok := u.input(title, "Type it again to confirm:", "", true, nil)
	if !ok {
		return "", false
	}
	if p1 != p2 {
		u.message(title, "The two passwords do not match.", true)
		return "", false
	}
	return p1, true
}

func pickEncryption(u *UI) {
	items := []Item{
		{Label: "No encryption", Desc: "The disk is not encrypted."},
		{Label: "Encrypt the system (LUKS)", Desc: "A passphrase is asked at every boot. Without it the data cannot be read."},
	}
	cur := 0
	if u.cfg.Encrypt {
		cur = 1
	}
	i, ok := u.choose("Disk encryption", items, cur, nil)
	if !ok {
		return
	}
	if i == 0 {
		u.cfg.Encrypt, u.cfg.LuksPass = false, ""
		return
	}
	if p, ok := askPassword(u, "Disk encryption", "Encryption passphrase:"); ok {
		u.cfg.Encrypt, u.cfg.LuksPass = true, p
	}
}

// pickOne règle une valeur parmi une liste fixe.
func pickOne(u *UI, title string, target *string, items []Item) {
	cur := 0
	for i, it := range items {
		if it.Value == *target {
			cur = i
		}
	}
	if i, ok := u.choose(title, items, cur, nil); ok {
		*target = items[i].Value
	}
}

var swapItems = []Item{
	{"zram", "Compressed swap in RAM. Fast, no disk space used. Recommended.", "zram"},
	{"Swap file", "A 4 GB swap file on the disk.", "file"},
	{"None", "No swap.", "none"},
}

var initItems = []Item{
	{"OpenRC", "Artix's default init. Dependency-based, well documented, the most widely used.", "openrc"},
	{"runit", "Very small and fast. Services are simple run scripts in directories.", "runit"},
	{"s6", "Modular supervision suite. Powerful, but more advanced to manage.", "s6"},
	{"dinit", "Small, modern init with dependencies and a simple service syntax.", "dinit"},
}

var kernelItems = []Item{
	{"linux", "Latest stable kernel. Recommended.", "linux"},
	{"linux-lts", "Long-term support kernel. Older, very stable.", "linux-lts"},
	{"linux-zen", "Tuned for desktop responsiveness.", "linux-zen"},
}

var privItems = []Item{
	{"doas", "Small and simple. Run admin commands with: doas <command>", "doas"},
	{"sudo", "The classic. Run admin commands with: sudo <command>", "sudo"},
}

func pickDesktops(u *UI) {
	items := make([]Item, len(desktops))
	for i, d := range desktops {
		items[i] = Item{Label: d.Label, Desc: d.Desc + " Downloaded during install, not on the ISO.", Value: d.ID}
	}
	checked := map[string]bool{}
	for k, v := range u.cfg.Desktops {
		checked[k] = v
	}
	if _, ok := u.choose("Desktop / WM", items, 0, checked); ok {
		u.cfg.Desktops = checked
	}
}

func desktopsValue(c *Config) string {
	sel := selectedDesktops(c)
	if len(sel) == 0 {
		return "Desktop / WM: none (command line only)"
	}
	names := make([]string, len(sel))
	for i, d := range sel {
		names[i] = d.Label
	}
	return "Desktop / WM: " + strings.Join(names, ", ") + "\nLogin manager: " + displayManager(c) + " (automatic)"
}

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var userRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,30}$`)

func pickHostname(u *UI) {
	v, ok := u.input("Hostname", "Name of this computer on the network:", u.cfg.Hostname, false, func(s string) string {
		if !hostRe.MatchString(s) {
			return "Use lowercase letters, digits and hyphens only."
		}
		return ""
	})
	if ok {
		u.cfg.Hostname = v
	}
}

func pickUser(u *UI) {
	name, ok := u.input("User account", "Username (this user is the administrator):", u.cfg.User, false, func(s string) string {
		if !userRe.MatchString(s) {
			return "Start with a lowercase letter; then lowercase letters, digits, - or _."
		}
		if s == "root" {
			return "root is reserved."
		}
		return ""
	})
	if !ok {
		return
	}
	if p, ok := askPassword(u, "User account", "Password for "+name+":"); ok {
		u.cfg.User, u.cfg.Pass = name, p
	}
}

func buildEntries() {
	lbl := func(s string) func() string { return func() string { return s } }
	itemLabel := func(items []Item, v string) string {
		for _, it := range items {
			if it.Value == v {
				return it.Label
			}
		}
		return v
	}
	entries = []Entry{
		{Label: lbl("Internet connection"), Action: pickInternet,
			Value: func(c *Config) string {
				if isOnline {
					return "Internet: connected"
				}
				return "Internet: offline"
			},
			Help: lbl("Luna downloads the system during the install, so a connection is required. Cable connections work on their own; use this entry for Wi-Fi.")},

		{Label: lbl("Language"), Action: pickLanguage, Gap: true,
			Value: func(c *Config) string { return "Language: " + c.Locale + ".UTF-8" },
			Help:  lbl("Language of the installed system. One language per country. The installer itself stays in English.")},
		{Label: lbl("Keyboard layout"), Action: pickKeyboard,
			Value: func(c *Config) string { return "Keyboard: " + c.Keymap },
			Help:  lbl("One layout per country. Applied immediately and kept on the installed system.")},
		{Label: lbl("Timezone"), Action: pickTimezone,
			Value: func(c *Config) string { return "Timezone: " + c.Timezone },
			Help:  lbl("One timezone per country.")},

		{Label: lbl("Disk"), Action: pickDisk, Gap: true,
			Value: func(c *Config) string {
				if c.Disk == "" {
					return "Disk: (not set)"
				}
				if c.DiskMode == "manual" {
					s := "Disk: " + c.Disk + " (manual)\nRoot: " + c.RootPart
					if c.EFIPart != "" {
						s += "\nEFI:  " + c.EFIPart
					}
					return s
				}
				return "Disk: " + c.Disk + " (automatic, whole disk erased)"
			},
			Help: lbl("Where Luna is installed. Automatic uses the whole disk; manual lets you keep other partitions. Filesystem: ext4.")},
		{Label: lbl("Disk encryption"), Action: pickEncryption,
			Value: func(c *Config) string { return "Encryption: " + yesNo(c.Encrypt) },
			Help:  lbl("Optional LUKS encryption of the system partition.")},
		{Label: lbl("Swap"), Action: func(u *UI) { pickOne(u, "Swap", &u.cfg.Swap, swapItems) },
			Value: func(c *Config) string { return "Swap: " + itemLabel(swapItems, c.Swap) },
			Help:  lbl("Extra memory used when RAM is full.")},

		{Label: lbl("Init system"), Action: func(u *UI) { pickOne(u, "Init system", &u.cfg.Init, initItems) }, Gap: true,
			Value: func(c *Config) string { return "Init: " + itemLabel(initItems, c.Init) },
			Help:  lbl("The program that starts the system and its services. The matching service packages are installed automatically.")},
		{Label: lbl("Kernel"), Action: func(u *UI) { pickOne(u, "Kernel", &u.cfg.Kernel, kernelItems) },
			Value: func(c *Config) string { return "Kernel: " + c.Kernel },
			Help:  lbl("The Linux kernel to install.")},

		{Label: lbl("Desktop / WM"), Action: pickDesktops, Gap: true,
			Value: desktopsValue,
			Help:  lbl("Pick one or more desktops or window managers, or none for a command-line system. They are downloaded with pacman during the install. The login manager and the graphics driver are chosen automatically.")},
		{Label: lbl("Recommended packages"), Action: func(u *UI) { u.cfg.Recommended = !u.cfg.Recommended },
			Value: func(c *Config) string { return "Recommended packages: " + yesNo(c.Recommended) },
			Help:  lbl("Firefox, a terminal, sound (PipeWire) and a few basic tools. Only installed with a desktop or WM. Press Enter to switch.")},

		{Label: lbl("Hostname"), Action: pickHostname, Gap: true,
			Value: func(c *Config) string { return "Hostname: " + c.Hostname },
			Help:  lbl("Name of this computer on the network.")},
		{Label: lbl("User account"), Action: pickUser,
			Value: func(c *Config) string { return "User: " + unset(c.User) },
			Help:  lbl("Your account. It is the administrator; the root account is locked.")},
		{Label: lbl("doas / sudo"), Action: func(u *UI) { pickOne(u, "doas / sudo", &u.cfg.Priv, privItems) },
			Value: func(c *Config) string { return "Admin command: " + c.Priv },
			Help:  lbl("The command used to run something as administrator.")},

		{Label: lbl("Install"), Action: startInstall, Gap: true,
			Value: func(c *Config) string { return strings.Join(missing(c), "\n") },
			Help:  lbl("Shows a summary, then installs Luna. Nothing is written to the disk before you confirm.")},
	}
}

// missing liste ce qui empêche de lancer l'installation.
func missing(c *Config) []string {
	var m []string
	if !isOnline {
		m = append(m, "Missing: internet connection")
	}
	if c.Disk == "" {
		m = append(m, "Missing: disk")
	}
	if c.User == "" {
		m = append(m, "Missing: user account")
	}
	if len(m) == 0 {
		m = append(m, "Ready to install.")
	}
	return m
}
