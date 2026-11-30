package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Original GOANIME lettering. The compact cut keeps each counter open on
// narrow terminals instead of resampling the larger letters.
var welcomeTitleWide = strings.Split(`#                                                                          #
 ###                                                                    ####
  ##########    ####        ###    ##    ##  ######  ##      ##  ##########
    ########   ######      ####    ###   ##   #####  ###    ###  ########
   ###        ###  ###     #####   ####  ##    ##    ####  ####  ##
   ##         ##    ##    ### ##   ####  ##    ##    ####  ####  ##
   ##   ####  ##    ##    ##  ##   ## ## ##    ##    ## #### ##  #######
   ##    ###  ##    ##   ###  ###  ## ## ##    ##    ##  ##  ##  ######
   ##     ##  ##    ##   ########  ##  ####    ##    ##  ##  ##  ##
   ###    ##  ###  ###  #########  ##  ####    ##    ##      ##  ##
    ########   ######   ##     ##  ##   ###  #####   ##      ##  ########
     ######     ####    ##     ##  ##    ##  ######  ##      ##  #########
      ##                                                               ###
       #                                                                 ##`, "\n")

var welcomeTitleCompact = strings.Split(`#                                #
 ###  ##   ##  #  # ### #   # ####
#    #  # #  # ## #  #  ## ## #
#    #  # #  # ## #  #  # # # #
# ## #  # #### # ##  #  # # # ###
#  # #  # #  # # ##  #  #   # #
#  # #  # #  # #  #  #  #   # #
 ###  ##  #  # #  # ### #   # ####
 #                               #`, "\n")

func renderWelcomeTitle(width int, dark bool) string {
	letters := welcomeTitleWide
	lean := 1
	if width < len(welcomeTitleWide[0])+lean {
		letters = welcomeTitleCompact
		lean = 0
	}
	tone := lipgloss.LightDark(dark)
	palette := [10]color.Color{
		1: tone(lipgloss.Color("#25262F"), lipgloss.Color("#EDF2F7")),
		2: tone(lipgloss.Color("#515563"), lipgloss.Color("#AFBDCA")),
		3: tone(lipgloss.Color("#8E2935"), lipgloss.Color("#F36165")),
		4: tone(lipgloss.Color("#303945"), lipgloss.Color("#EDF9FF")),
		5: tone(lipgloss.Color("#6F2C39"), lipgloss.Color("#E4A0A4")),
	}
	return renderWelcomePixels(len(letters[0])+lean, (len(letters)+1)/2, palette, func(x, y int) int {
		if y >= len(letters) {
			return 0
		}
		x -= lean * (len(letters) - 1 - y) / (len(letters) - 1)
		if x < 0 || x >= len(letters[y]) || letters[y][x] != '#' {
			return 0
		}
		// A silver bevel follows the upper edges. The bottom edge catches
		// the red of the dragon without breaking up the strokes.
		switch {
		case y >= len(letters)-2:
			return 3
		case y == len(letters)-3 && len(letters) > 7:
			return 5
		case y == 0 || x >= len(letters[y-1]) || letters[y-1][x] != '#':
			return 4
		case x+1 == len(letters[y]) || letters[y][x+1] != '#':
			return 2
		default:
			return 1
		}
	})
}
