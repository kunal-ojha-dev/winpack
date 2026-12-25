package ui

import "charm.land/bubbles/v2/textinput"

// newSearch builds the query field used by the Search tab. The placeholder is
// also the empty-state hint, so it contains the next action.
func newSearch() textinput.Model {
	input := textinput.New()
	input.Prompt = "> "
	input.Placeholder = "type a query, then press enter"
	input.CharLimit = 128
	input.SetStyles(inputStyles())

	return input
}
