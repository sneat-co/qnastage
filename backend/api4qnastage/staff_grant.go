// Copyright 2026 Sneat.co
package api4qnastage

import (
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"net/http"
)

const (
	PathGrantStaffRole  = "grant_staff_role"
	PathRevokeStaffRole = "revoke_staff_role"
)

type StaffGrantBody struct {
	Code      string `json:"code"`
	ContactID string `json:"contactID"`
	Role      string `json:"role"`
}

func (a *API) grantStaffRole(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b StaffGrantBody) (*f.StaffGrantAnswer, error) {
		return fac.GrantStaffRoleByCode(r.Context(), c, f.StaffGrantRequest{Code: b.Code, ContactID: b.ContactID, Role: b.Role})
	})
}

// revokeStaffRole removes a viewer (L35), with grant_staff_role's body.
func (a *API) revokeStaffRole(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b StaffGrantBody) (*f.StaffGrantAnswer, error) {
		return fac.RevokeStaffRoleByCode(r.Context(), c, f.StaffGrantRequest{Code: b.Code, ContactID: b.ContactID, Role: b.Role})
	})
}
