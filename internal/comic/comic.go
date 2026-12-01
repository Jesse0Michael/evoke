// Package comic lays generated panel art out as a comic page and letters it.
//
// The words are drawn here rather than by the image model: no diffusion model
// letters reliably, and text drawn after generation stays exact and can be
// redrawn from the page's JSON without regenerating the art.
package comic

// MaxPanels caps one page. Each panel is a full generation, so the cap is what
// keeps one long reply from queuing an evening of GPU time.
const MaxPanels = 4

// Page is one comic page: a reply storyboarded into panels.
type Page struct {
	Panels []Panel `json:"panels"`
}

// Panel is one generated image and the words lettered onto it.
type Panel struct {
	// Shot is the framing, in booru tags ("close-up", "full body, from side").
	Shot string `json:"shot"`
	// Action is what is happening, as a short plain phrase ("slides a folder
	// across the desk"). It leads the prompt after the framing, since the
	// action is what a panel is for and tags alone draw a portrait.
	Action string `json:"action,omitempty"`
	// Tags is what is visible in the panel, in booru tags.
	Tags string `json:"tags"`
	// Apparel and Environment are what the subject wears and where the panel
	// is set, empty unless the transcript establishes them. Empty leaves the
	// character file's own ?APPAREL and ?ENVIRONMENT defaults standing.
	Apparel     string `json:"apparel,omitempty"`
	Environment string `json:"environment,omitempty"`
	Dialogue    []Line `json:"dialogue,omitempty"`
	// Image is the generated art's file path, empty until it is generated.
	Image string `json:"image,omitempty"`
}

// Line is one piece of lettering.
type Line struct {
	Speaker string `json:"speaker,omitempty"`
	Kind    Kind   `json:"kind"`
	Text    string `json:"text"`
}

// Kind selects how a line is lettered.
type Kind string

const (
	Speech  Kind = "speech"
	Thought Kind = "thought"
	Caption Kind = "caption"
)

// Valid reports whether k is one of the lettering kinds.
func (k Kind) Valid() bool {
	switch k {
	case Speech, Thought, Caption:
		return true
	}
	return false
}
