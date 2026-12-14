package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The hoopoe, as pixel grids: o cinnamon, k dark, w white, b bill, e eye.
// Two pixel rows make one row of text, drawn with half blocks.
var (
	birdArt = []string{
		".......k.k.k.k.........",
		"......kokokoko.........",
		".......ooooooo.........",
		".......oooooo..........",
		".......ooeooo..........",
		".......ooooooobbbb.....",
		"........ooooo....bb....",
		"......ooooooo..........",
		"....kwkwooooo..........",
		"...kwkwkwkooo..........",
		"..kwkwkwkwoo...........",
		".kkwwkk...k.k..........",
	}
	// The small bird that walks the progress bar. Its crest goes up while an
	// item is being worked on, as a hoopoe's does when something has its
	// attention.
	miniAlert = []string{
		"k.k.k...",
		".ooo....",
		".oeobbb.",
		".ooo....",
	}
	miniCalm = []string{
		"........",
		"kooo....",
		".oeobbb.",
		".ooo....",
	}

	inks = map[rune]lipgloss.TerminalColor{
		'o': lipgloss.Color("#D67A3E"),
		'k': lipgloss.AdaptiveColor{Light: "#282422", Dark: "#6A5C52"},
		'w': lipgloss.AdaptiveColor{Light: "#B8B0A4", Dark: "#F0ECE4"},
		'b': lipgloss.AdaptiveColor{Light: "#5A5048", Dark: "#9A8E82"},
		'e': lipgloss.Color("#141212"),
	}
)

func pixels(art []string) []string {
	var out []string
	for y := 0; y+1 < len(art); y += 2 {
		var line strings.Builder
		top, bottom := []rune(art[y]), []rune(art[y+1])
		for x := range top {
			t, b := inks[top[x]], inks[bottom[x]]
			switch {
			case t == nil && b == nil:
				line.WriteString(" ")
			case b == nil:
				line.WriteString(lipgloss.NewStyle().Foreground(t).Render("▀"))
			case t == nil:
				line.WriteString(lipgloss.NewStyle().Foreground(b).Render("▄"))
			default:
				line.WriteString(lipgloss.NewStyle().Foreground(t).Background(b).Render("▀"))
			}
		}
		out = append(out, line.String())
	}
	return out
}
