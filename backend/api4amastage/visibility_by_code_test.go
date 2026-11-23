package api4amastage

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// set_show_visibility_by_code: Studio's switch by code; the Space's owner or
// admin only, any state but cancelled (set_show_visibility's rules).
func TestSetShowVisibilityByCodeHTTP(t *testing.T) {
	e := newEnv(t)
	body := `{"code":"` + e.code + `","visibility":"public"}`
	w := e.must(http.MethodPost, PathSetShowVisibilityByCode, uidOwner, body)
	require.JSONEq(t, `{"visibility":"public"}`, w.Body.String())
	require.Equal(t, http.StatusUnauthorized, e.do(http.MethodPost, PathSetShowVisibilityByCode, "", body).Code)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathSetShowVisibilityByCode, uidViewerA, body).Code)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathSetShowVisibilityByCode, uidOwner, `{"code":"zzzzzz","visibility":"public"}`).Code)
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathSetShowVisibilityByCode, uidOwner, `{"code":"`+e.code+`","visibility":"secret"}`).Code)
	w = e.must(http.MethodGet, e.path(PathHostBoard), uidOwner, "")
	require.Contains(t, w.Body.String(), `"visibility":"public"`)
}
