package main

import (
	"strings"

	"github.com/gdamore/tcell/v2"
)

const version = "0.1.0"
const menuW = 30 // largeur de la colonne de gauche

type UI struct {
	s   tcell.Screen
	cfg *Config
	dry bool
	// état du menu principal, gardé pour redessiner derrière les sous-écrans
	menuSel int
}

// Item est une ligne d'une liste de choix.
type Item struct {
	Label string
	Desc  string
	Value string
}

func (u *UI) size() (int, int) { return u.s.Size() }

func (u *UI) put(x, y int, text string, st tcell.Style) int {
	w, h := u.size()
	if y < 0 || y >= h {
		return x
	}
	for _, r := range text {
		if x >= w {
			break
		}
		if x >= 0 {
			u.s.SetContent(x, y, r, nil, st)
		}
		x++
	}
	return x
}

func (u *UI) fill(x, y, w int, st tcell.Style) {
	for i := 0; i < w; i++ {
		u.s.SetContent(x+i, y, ' ', nil, st)
	}
}

func runeLen(s string) int { return len([]rune(s)) }

func clip(s string, w int) string {
	r := []rune(s)
	if w <= 0 {
		return ""
	}
	if len(r) > w {
		if w > 3 {
			return string(r[:w-3]) + "..."
		}
		return string(r[:w])
	}
	return s
}

// wrap coupe un texte en lignes d'au plus w colonnes.
func wrap(s string, w int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			if line != "" && runeLen(line)+1+runeLen(word) > w {
				out = append(out, line)
				line = word
			} else if line == "" {
				line = word
			} else {
				line += " " + word
			}
		}
		out = append(out, line)
	}
	return out
}

// frame dessine le fond, la barre de titre, l'en-tête et la barre des touches.
func (u *UI) frame(keys [][2]string) {
	w, h := u.size()
	u.s.SetStyle(stBase)
	u.s.Clear()
	u.fill(0, 0, w, stTitle)
	t := "Luna installer - luna-install " + version
	if u.dry {
		t += T("  [simulation]", "  [dry run]")
	}
	u.put((w-runeLen(t))/2, 0, t, stTitle)
	u.put(2, 2, T("Configure ton installation Luna", "Set up your Luna installation"), stAccent)
	u.put(2, 3, T("Règle chaque entrée, puis choisis Installer.", "Configure each entry, then choose Install."), stBase)
	u.fill(0, h-1, w, stKey)
	x := 2
	for _, k := range keys {
		x = u.put(x, h-1, k[0], stKeyB)
		x = u.put(x+1, h-1, k[1], stKey) + 3
	}
}

// box dessine un cadre avec un titre.
func (u *UI) box(x, y, w, h int, title string) {
	if w < 2 || h < 2 {
		return
	}
	for i := 1; i < w-1; i++ {
		u.s.SetContent(x+i, y, '─', nil, stBorder)
		u.s.SetContent(x+i, y+h-1, '─', nil, stBorder)
	}
	for j := 1; j < h-1; j++ {
		u.s.SetContent(x, y+j, '│', nil, stBorder)
		u.s.SetContent(x+w-1, y+j, '│', nil, stBorder)
	}
	u.s.SetContent(x, y, '┌', nil, stBorder)
	u.s.SetContent(x+w-1, y, '┐', nil, stBorder)
	u.s.SetContent(x, y+h-1, '└', nil, stBorder)
	u.s.SetContent(x+w-1, y+h-1, '┘', nil, stBorder)
	if title != "" {
		u.put(x+2, y, " "+clip(title, w-6)+" ", stAccent)
	}
}

// panel renvoie la zone du panneau de droite.
func (u *UI) panel() (x, y, w, h int) {
	sw, sh := u.size()
	return menuW + 2, 5, sw - menuW - 3, sh - 7
}

// scrollList dessine une liste défilante et renvoie le nouvel offset.
func (u *UI) scrollList(x, y, w, h int, labels []string, sel, off int, active bool) int {
	if sel < off {
		off = sel
	}
	if sel >= off+h {
		off = sel - h + 1
	}
	if off < 0 {
		off = 0
	}
	for i := 0; i < h && off+i < len(labels); i++ {
		st := stBase
		prefix := "  "
		if off+i == sel {
			prefix = "> "
			if active {
				st = stSel
				u.fill(x, y+i, w, st)
			} else {
				st = stAccent
			}
		}
		u.put(x, y+i, prefix+clip(labels[off+i], w-3), st)
	}
	if off > 0 {
		u.put(x+w-1, y, "▲", stBorder)
	}
	if off+h < len(labels) {
		u.put(x+w-1, y+h-1, "▼", stBorder)
	}
	return off
}

var listKeys = [][2]string{}

func keysList() [][2]string {
	return [][2]string{{"↑↓", T("déplacer", "move")}, {T("Entrée", "Enter"), T("choisir", "select")}, {"/", T("rechercher", "search")}, {T("Échap", "Esc"), T("retour", "back")}}
}

// choose affiche une liste dans le panneau de droite. Avec multi, Espace coche
// et Entrée valide ; checked est alors modifié sur place.
func (u *UI) choose(title string, items []Item, sel int, checked map[string]bool) (int, bool) {
	filter, filtering, off := "", false, 0
	multi := checked != nil
	for {
		// filtrage
		var idx []int
		for i, it := range items {
			if filter == "" || strings.Contains(strings.ToLower(it.Label), strings.ToLower(filter)) {
				idx = append(idx, i)
			}
		}
		pos := 0
		for p, i := range idx {
			if i == sel {
				pos = p
			}
		}
		if len(idx) > 0 {
			sel = idx[pos]
		}
		keys := keysList()
		if multi {
			keys = [][2]string{{"↑↓", T("déplacer", "move")}, {T("Espace", "Space"), T("cocher", "toggle")}, {T("Entrée", "Enter"), T("valider", "confirm")}, {T("Échap", "Esc"), T("retour", "back")}}
		}
		u.frame(keys)
		u.drawMenu(false)
		x, y, w, h := u.panel()
		u.box(x, y, w, h, title)
		labels := make([]string, len(idx))
		for p, i := range idx {
			labels[p] = items[i].Label
			if multi {
				mark := "[ ] "
				if checked[items[i].Value] {
					mark = "[x] "
				}
				labels[p] = mark + labels[p]
			}
		}
		descH := 4
		listH := h - 2 - descH
		off = u.scrollList(x+1, y+1, w-2, listH, labels, pos, off, true)
		for i := 1; i < w-1; i++ {
			u.s.SetContent(x+i, y+h-1-descH, '─', nil, stBorder)
		}
		if filtering || filter != "" {
			u.put(x+2, y+h-1-descH, " / "+filter+"_ ", stAccent)
		}
		if len(idx) > 0 {
			for i, l := range wrap(items[sel].Desc, w-4) {
				if i < descH-1 {
					u.put(x+2, y+h-descH+i, l, stBase)
				}
			}
		} else {
			u.put(x+2, y+h-descH, T("Aucun résultat.", "No match."), stDim)
		}
		u.s.Show()

		ev, ok := u.s.PollEvent().(*tcell.EventKey)
		if !ok {
			continue
		}
		move := func(d int) {
			if len(idx) == 0 {
				return
			}
			pos += d
			if pos < 0 {
				pos = 0
			}
			if pos >= len(idx) {
				pos = len(idx) - 1
			}
			sel = idx[pos]
		}
		switch ev.Key() {
		case tcell.KeyEscape:
			if filtering || filter != "" {
				filter, filtering = "", false
				continue
			}
			return sel, false
		case tcell.KeyEnter:
			if filtering && multi {
				filtering = false
				continue
			}
			if len(idx) > 0 {
				return sel, true
			}
		case tcell.KeyUp:
			move(-1)
		case tcell.KeyDown:
			move(1)
		case tcell.KeyPgUp:
			move(-listH)
		case tcell.KeyPgDn:
			move(listH)
		case tcell.KeyHome:
			move(-len(items))
		case tcell.KeyEnd:
			move(len(items))
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if r := []rune(filter); len(r) > 0 {
				filter = string(r[:len(r)-1])
			}
		case tcell.KeyRune:
			r := ev.Rune()
			switch {
			case r == '/' && !filtering:
				filtering = true
			case filtering:
				filter += string(r)
			case r == ' ' && multi && len(idx) > 0:
				checked[items[sel].Value] = !checked[items[sel].Value]
			case r == 'k':
				move(-1)
			case r == 'j':
				move(1)
			}
		}
	}
}

// input demande un texte. secret masque la saisie. check peut refuser la valeur.
func (u *UI) input(title, prompt, val string, secret bool, check func(string) string) (string, bool) {
	errMsg := ""
	for {
		u.frame([][2]string{{T("Entrée", "Enter"), T("valider", "confirm")}, {T("Échap", "Esc"), T("retour", "back")}})
		u.drawMenu(false)
		x, y, w, h := u.panel()
		u.box(x, y, w, h, title)
		ly := y + 2
		for _, l := range wrap(prompt, w-4) {
			u.put(x+2, ly, l, stBase)
			ly++
		}
		ly++
		u.fill(x+2, ly, w-4, stField)
		shown := val
		if secret {
			shown = strings.Repeat("*", runeLen(val))
		}
		r := []rune(shown)
		if len(r) > w-6 {
			r = r[len(r)-(w-6):]
		}
		cx := u.put(x+3, ly, string(r), stField)
		u.s.ShowCursor(cx, ly)
		if errMsg != "" {
			for i, l := range wrap(errMsg, w-4) {
				u.put(x+2, ly+2+i, l, stErr)
			}
		}
		u.s.Show()
		ev, ok := u.s.PollEvent().(*tcell.EventKey)
		if !ok {
			continue
		}
		switch ev.Key() {
		case tcell.KeyEscape:
			u.s.HideCursor()
			return "", false
		case tcell.KeyEnter:
			if check != nil {
				if errMsg = check(val); errMsg != "" {
					continue
				}
			}
			u.s.HideCursor()
			return val, true
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if r := []rune(val); len(r) > 0 {
				val = string(r[:len(r)-1])
			}
		case tcell.KeyCtrlU:
			val = ""
		case tcell.KeyRune:
			val += string(ev.Rune())
		}
	}
}

// message affiche un texte dans le panneau et attend une touche.
func (u *UI) message(title, text string, isErr bool) {
	for {
		u.frame([][2]string{{T("Entrée", "Enter"), T("continuer", "continue")}})
		u.drawMenu(false)
		x, y, w, h := u.panel()
		u.box(x, y, w, h, title)
		st := stBase
		if isErr {
			st = stErr
		}
		for i, l := range wrap(text, w-4) {
			if i < h-3 {
				u.put(x+2, y+2+i, l, st)
			}
		}
		u.s.Show()
		if ev, ok := u.s.PollEvent().(*tcell.EventKey); ok {
			if ev.Key() == tcell.KeyEnter || ev.Key() == tcell.KeyEscape {
				return
			}
		}
	}
}

// busy affiche un message d'attente pendant une opération bloquante.
func (u *UI) busy(title, text string) {
	u.frame(nil)
	u.drawMenu(false)
	x, y, w, h := u.panel()
	u.box(x, y, w, h, title)
	u.put(x+2, y+2, clip(text, w-4), stBase)
	u.s.Show()
}
