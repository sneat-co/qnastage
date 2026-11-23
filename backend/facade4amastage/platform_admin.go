package facade4amastage

import (
	"errors"
	"net/http"
)

// PlatformAdminCheck authorizes the platform admin on one request. It
// answers nil for the admin, ErrUnauthenticated without a verified sign-in,
// ErrNotPlatformAdmin for anyone else; any other error refuses the request
// too (fail closed).
type PlatformAdminCheck func(r *http.Request) error

// ErrNotPlatformAdmin refuses an admin route to a signed-in non-admin.
var ErrNotPlatformAdmin = errors.New("amastage: platform admin only")
