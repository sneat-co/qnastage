// Copyright (c) 2026 Sneat.co
package amastageext

import (
	f "github.com/sneat-co/amastage/backend/facade4amastage"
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
