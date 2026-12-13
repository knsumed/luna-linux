package main

import (
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"
)

// Palette Luna, inspirée de Princess Luna : nuit indigo, crinière pervenche,
// clair de lune. Dans le tty Linux (8 couleurs), on redéfinit la palette de la
// console avec ces valeurs ; ailleurs on utilise les couleurs RGB.
const (
	cBg     = 0 // nuit indigo
	cErr    = 1 // rose (erreurs)
	cKeyFg  = 2 // lavande (texte de la barre du bas)
	cSel    = 3 // pervenche pâle (ligne sélectionnée)
	cBorder = 4 // bleu crinière (bordures, texte discret)
	cKeyBg  = 5 // indigo (barre du bas, champs)
	cTitle  = 6 // pervenche (barre de titre, accents)
	cFg     = 7 // clair de lune (texte)
)

var palette = [8]int32{
	0x0E0B2B, 0xF2A7C3, 0xB9BEF2, 0xC9D0FF,
	0x6F78D6, 0x1F1B52, 0x8FA0F0, 0xE9E6FF,
}

var consoleMode = os.Getenv("TERM") == "linux"

func setConsolePalette() {
	if !consoleMode {
		return
	}
	for i, c := range palette {
		// 0-7 et 8-15 identiques : le gras ne change pas la couleur.
		fmt.Printf("\033]P%X%06X\033]P%X%06X", i, c, i+8, c)
	}
}

func resetConsolePalette() {
	if consoleMode {
		fmt.Print("\033]R")
	}
}

func col(i int) tcell.Color {
	if consoleMode {
		return tcell.PaletteColor(i)
	}
	return tcell.NewHexColor(palette[i])
}

var (
	stBase, stTitle, stSel, stBorder, stKey, stKeyB, stAccent, stDim, stErr, stField tcell.Style
)

func initStyles() {
	d := tcell.StyleDefault
	stBase = d.Foreground(col(cFg)).Background(col(cBg))
	stTitle = d.Foreground(col(cBg)).Background(col(cTitle))
	stSel = d.Foreground(col(cBg)).Background(col(cSel))
	stBorder = d.Foreground(col(cBorder)).Background(col(cBg))
	stKey = d.Foreground(col(cKeyFg)).Background(col(cKeyBg))
	stKeyB = d.Foreground(col(cFg)).Background(col(cKeyBg)).Bold(true)
	stAccent = d.Foreground(col(cTitle)).Background(col(cBg)).Bold(true)
	stDim = stBorder
	stErr = d.Foreground(col(cErr)).Background(col(cBg))
	stField = d.Foreground(col(cFg)).Background(col(cKeyBg))
}
