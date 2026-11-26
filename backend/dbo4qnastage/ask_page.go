package dbo4qnastage

import "time"

// AskPage is a reserved, Space-owned handle.
type AskPage struct {
	Handle      string    `json:"handle" firestore:"handle"`
	PublishedAt time.Time `json:"publishedAt" firestore:"publishedAt"`
}

// AskQuestion is server-only. Public responses use an explicit projection.
type AskQuestion struct {
	AuthorUserID   string    `json:"authorUserId" firestore:"authorUserId"`
	Kind           string    `json:"kind" firestore:"kind"`
	Text           string    `json:"text" firestore:"text"`
	MediaRef       string    `json:"mediaRef,omitempty" firestore:"mediaRef,omitempty"`
	State          string    `json:"state" firestore:"state"`
	CreatedAt      time.Time `json:"createdAt" firestore:"createdAt"`
	ApprovedAt     time.Time `json:"approvedAt,omitempty" firestore:"approvedAt,omitempty"`
	ConsentVersion string    `json:"consentVersion" firestore:"consentVersion"`
	ConsentedAt    time.Time `json:"consentedAt" firestore:"consentedAt"`
}
