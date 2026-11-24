// Copyright 2026 Sneat.co
package dbo4qnastage

import "time"

// FollowUpRoom is private to the show. Membership is keyed by authenticated user.
type FollowUpRoom struct {
	OpenedAt  time.Time                 `json:"openedAt" firestore:"openedAt"`
	Name      string                    `json:"name" firestore:"name"`
	Open      bool                      `json:"open" firestore:"open"`
	Members   map[string]FollowUpMember `json:"members" firestore:"members"`
	Transfers map[string]string         `json:"transfers" firestore:"transfers"`
}

type FollowUpMember struct {
	EntryRequest        string    `json:"entryRequest,omitempty" firestore:"entryRequest,omitempty"`
	SourceBlockedSince  time.Time `json:"sourceBlockedSince" firestore:"sourceBlockedSince"`
	PrivateBlockedSince time.Time `json:"privateBlockedSince,omitempty" firestore:"privateBlockedSince,omitempty"`
	Staff               bool      `json:"staff,omitempty" firestore:"staff,omitempty"`
}
