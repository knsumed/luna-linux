package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Logo ASCII de Luna au format fastfetch ($1 = tache, $2 = lune), affiché à
// l'accueil et à la fin. Généré par branding/make_logo.py.
//
//go:embed branding/logo.txt
var logo string

// Config contient tous les choix faits dans l'installeur.
type Config struct {
	Locale      string // ex. fr_FR
	Keymap      string
	Timezone    string
	Disk        string
	DiskMode    string // auto | manual
	RootPart    string // mode manuel
	EFIPart     string // mode manuel
	Encrypt     bool
	LuksPass    string
	Swap        string // zram | file | none
	Init        string // openrc | runit | s6 | dinit
	Kernel      string
	Desktops    map[string]bool
	Recommended bool
	Hostname    string
	User        string
	Pass        string
	Priv        string // doas | sudo
}

var lang = "en" // interface en anglais uniquement

// T choisit le texte selon la langue de l'interface.
func T(fr, en string) string {
	if lang == "en" {
		return en
	}
	return fr
}

type Entry struct {
	Label  func() string
	Value  func(c *Config) string
	Help   func() string
	Action func(u *UI)
	Gap    bool // ligne vide avant cette entrée
}

var entries []Entry

func yesNo(b bool) string {
	if b {
		return T("oui", "yes")
	}
	return T("non", "no")
}

func unset(s string) string {
	if s == "" {
		return T("(non réglé)", "(not set)")
	}
	return s
}

// menuLines renvoie pour chaque ligne affichée l'index de l'entrée, ou -1.
func menuLines() []int {
	var l []int
	for i, e := range entries {
		if e.Gap && i > 0 {
			l = append(l, -1)
		}
		l = append(l, i)
	}
	return l
}

var menuOff int

func (u *UI) drawMenu(active bool) {
	_, sh := u.size()
	y0, h := 5, sh-7
	lines := menuLines()
	selLine := 0
	for i, e := range lines {
		if e == u.menuSel {
			selLine = i
		}
	}
	if selLine < menuOff {
		menuOff = selLine
	}
	if selLine >= menuOff+h {
		menuOff = selLine - h + 1
	}
	if menuOff+h > len(lines) {
		menuOff = max(0, len(lines)-h)
	}
	for i := 0; i < h && menuOff+i < len(lines); i++ {
		e := lines[menuOff+i]
		if e < 0 {
			continue
		}
		label := clip(entries[e].Label(), menuW-4)
		switch {
		case e == u.menuSel && active:
			u.fill(1, y0+i, menuW, stSel)
			u.put(1, y0+i, "> "+label, stSel)
		case e == u.menuSel:
			u.put(1, y0+i, "> "+label, stAccent)
		case active:
			u.put(3, y0+i, label, stBase)
		default:
			u.put(3, y0+i, label, stDim)
		}
	}
	if menuOff > 0 {
		u.put(menuW-2, y0, "▲", stBorder)
	}
	if menuOff+h < len(lines) {
		u.put(menuW-2, y0+h-1, "▼", stBorder)
	}
}

func (u *UI) mainMenu() {
	for {
		u.frame([][2]string{{"↑↓", T("déplacer", "move")}, {T("Entrée", "Enter"), T("choisir", "select")}, {"q", T("quitter", "quit")}})
		u.drawMenu(true)
		x, y, w, h := u.panel()
		u.box(x, y, w, h, "Info")
		e := entries[u.menuSel]
		ly := y + 1
		if e.Value != nil {
			for _, l := range strings.Split(e.Value(u.cfg), "\n") {
				u.put(x+2, ly, clip(l, w-4), stBase)
				ly++
			}
			ly++
		}
		if e.Help != nil {
			for _, l := range wrap(e.Help(), w-4) {
				if ly < y+h-1 {
					u.put(x+2, ly, l, stDim)
				}
				ly++
			}
		}
		u.s.Show()
		ev, ok := u.s.PollEvent().(*tcell.EventKey)
		if !ok {
			continue
		}
		switch ev.Key() {
		case tcell.KeyUp:
			if u.menuSel > 0 {
				u.menuSel--
			}
		case tcell.KeyDown:
			if u.menuSel < len(entries)-1 {
				u.menuSel++
			}
		case tcell.KeyHome:
			u.menuSel = 0
		case tcell.KeyEnd:
			u.menuSel = len(entries) - 1
		case tcell.KeyEnter:
			e.Action(u)
		case tcell.KeyCtrlC:
			return
		case tcell.KeyRune:
			switch ev.Rune() {
			case 'q':
				return
			case 'k':
				if u.menuSel > 0 {
					u.menuSel--
				}
			case 'j':
				if u.menuSel < len(entries)-1 {
					u.menuSel++
				}
			}
		}
	}
}

// welcome : premier écran, logo et message d'accueil.
func (u *UI) welcome() {
	for {
		w, h := u.size()
		u.s.SetStyle(stBase)
		u.s.Clear()
		u.fill(0, 0, w, stTitle)
		t := "Luna installer - luna-install " + version
		u.put((w-runeLen(t))/2, 0, t, stTitle)
		y := u.drawLogo((h - 4) / 2)
		for _, l := range []string{"Welcome to Luna", "The point of it is to have fun.", "", "Press Enter to start"} {
			st := stAccent
			if l != "Welcome to Luna" {
				st = stBase
			}
			u.put((w-runeLen(l))/2, y, l, st)
			y++
		}
		u.fill(0, h-1, w, stKey)
		x := u.put(2, h-1, "Enter", stKeyB)
		x = u.put(x+1, h-1, "start", stKey)
		x = u.put(x+3, h-1, "q", stKeyB)
		u.put(x+1, h-1, "quit", stKey)
		u.s.Show()
		ev, ok := u.s.PollEvent().(*tcell.EventKey)
		if !ok {
			continue
		}
		if ev.Key() == tcell.KeyEnter {
			return
		}
		if ev.Key() == tcell.KeyCtrlC || ev.Rune() == 'q' {
			u.s.Fini()
			resetConsolePalette()
			os.Exit(0)
		}
	}
}

// drawLogo dessine le logo centré autour de la ligne mid et renvoie la
// ligne où continuer le texte.
func (u *UI) drawLogo(mid int) int {
	w, h := u.size()
	lines := strings.Split(strings.TrimRight(logo, "\n "), "\n")
	if strings.TrimSpace(logo) == "" || h < len(lines)+10 {
		return mid // pas de logo, ou écran trop petit
	}
	plain := strings.NewReplacer("$1", "", "$2", "")
	lw := 0
	for _, l := range lines {
		lw = max(lw, runeLen(plain.Replace(l)))
	}
	y := max(2, mid-len(lines)/2-1)
	blot := stBase.Foreground(col(cTitle))
	moon := stBase.Foreground(col(cFg)).Bold(true)
	for i, l := range lines {
		x, st := (w-lw)/2, blot
		r := []rune(l)
		for k := 0; k < len(r); k++ {
			if r[k] == '$' && k+1 < len(r) && (r[k+1] == '1' || r[k+1] == '2') {
				st = blot
				if r[k+1] == '2' {
					st = moon
				}
				k++
				continue
			}
			u.s.SetContent(x, y+i, r[k], nil, st)
			x++
		}
	}
	return y + len(lines) + 1
}

func defaultConfig() *Config {
	return &Config{
		Locale: "en_US", Keymap: "us", Timezone: "America/New_York", DiskMode: "auto",
		Swap: "zram", Init: "openrc", Kernel: "linux", Desktops: map[string]bool{},
		Recommended: true, Hostname: "luna", Priv: "doas",
	}
}

var demo bool

func main() {
	dry := flag.Bool("dry-run", false, "simulate: nothing is written to disk")
	flag.BoolVar(&demo, "demo", false, "dry run with fake disks and networks")
	auto := flag.String("unattended", "", "install without the interface, from a JSON `file` of settings")
	flag.Parse()
	if demo {
		*dry = true
	}
	if !*dry && os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "luna-install: must run as root (or use --dry-run)")
		os.Exit(1)
	}
	if *auto != "" {
		cfg := defaultConfig()
		data, err := os.ReadFile(*auto)
		if err == nil {
			err = json.Unmarshal(data, cfg)
		}
		if err == nil && (cfg.Disk == "" || cfg.User == "" || cfg.Pass == "") {
			err = fmt.Errorf("Disk, User and Pass are required")
		}
		if err == nil {
			err = runUnattended(cfg, *dry)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "luna-install:", err)
			os.Exit(1)
		}
		return
	}
	setConsolePalette()
	s, err := tcell.NewScreen()
	if err == nil {
		err = s.Init()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "luna-install:", err)
		os.Exit(1)
	}
	initStyles()
	cfg := defaultConfig()
	u := &UI{s: s, cfg: cfg, dry: *dry}
	defer func() {
		s.Fini()
		resetConsolePalette()
	}()
	buildEntries()
	u.welcome()
	u.busy("Luna", "Checking the internet connection...")
	isOnline = online()
	u.menuSel = 1
	pickLanguage(u) // la langue d'abord
	u.menuSel = 0
	u.mainMenu()
}
