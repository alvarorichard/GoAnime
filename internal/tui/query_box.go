package tui

import "charm.land/lipgloss/v2"

// renderQueryBox distinguishes keyboard focus by line weight as well as color.
func renderQueryBox(theme *Theme, content string, width int, focused bool) string {
	if theme.NERV {
		return nervQueryBox(theme, content, width, focused)
	}
	border := lipgloss.NormalBorder()
	color := theme.Muted.GetForeground()
	if focused {
		border = lipgloss.ThickBorder()
		color = theme.Primary.GetForeground()
	}
	if Plain() || !GlyphCovered('━') {
		border = lipgloss.ASCIIBorder()
		if focused {
			border.Top, border.Bottom = "=", "="
		}
	}
	return lipgloss.NewStyle().Border(border, true).BorderForeground(color).
		Width(max(width-2, 8)).Render(content)
}
