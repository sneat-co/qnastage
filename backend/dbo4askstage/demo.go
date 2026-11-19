package dbo4askstage

import "time"

// DemoClaimDbo is ext/askstage/demos/{demoID} (L36, owner-approved
// 2026-11-19): written at a demo's Go live, completed after its End.
type DemoClaimDbo struct {
	// By is the signed-in user who pressed Go live (the account).
	By    string    `json:"by" firestore:"by"`
	Space string    `json:"space" firestore:"space"`
	Show  string    `json:"show" firestore:"show"`
	At    time.Time `json:"at" firestore:"at"`
	// Paid is a EUR 5 demo (L37); it counts toward neither free limit.
	Paid bool `json:"paid" firestore:"paid"`
	RTMP bool `json:"rtmp" firestore:"rtmp"`
	// Set after the End.
	EndedAt      *time.Time `json:"endedAt,omitempty" firestore:"endedAt,omitempty"`
	LiveSeconds  int        `json:"liveSeconds,omitempty" firestore:"liveSeconds,omitempty"`
	Participants int        `json:"participants,omitempty" firestore:"participants,omitempty"`
}
