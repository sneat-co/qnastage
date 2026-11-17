// Copyright (c) 2026 Sneat.co
package askstageext

import (
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"testing"
)

type memberOptionPort struct{ f.RoomMemberAccessReader }

func TestWithRoomMemberAccess(t *testing.T) {
	p := &memberOptionPort{}
	o := f.Options{}
	WithRoomMemberAccess(p)(&o)
	if o.RoomMemberAccess != p {
		t.Fatal("port not bound")
	}
	WithRoomMemberAccess(nil)(&o)
	if o.RoomMemberAccess != nil {
		t.Fatal("nil not preserved")
	}
}
