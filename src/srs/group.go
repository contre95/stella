package srs

// Group clusters multiple decks under a shared label.
type Group struct {
	ID     string
	UserID string
	Name   string
	// Skill is the Markdown guidance on how cards in this group's decks should
	// be written, meant for agents creating them. Empty means none.
	Skill string
}
