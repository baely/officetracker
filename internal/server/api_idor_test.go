package server

import (
	"net/http/httptest"
	"testing"

	"github.com/baely/officetracker/pkg/model"
)

// TestPopulateQueryParams_DoesNotOverrideMetaUserID is a regression test for the
// IDOR where any authenticated caller could act as any other user by supplying
// ?Meta.UserID=N on the query string. Meta is populated from the session
// (populateUserID) and the URL path (populateUrlParams), never from the query,
// so the query decoder must not be able to touch it.
func TestPopulateQueryParams_DoesNotOverrideMetaUserID(t *testing.T) {
	const sessionUserID = 42

	// Both the canonical and the lower-cased form gorilla/schema accepts.
	for _, qs := range []string{
		"?Meta.UserID=999",
		"?meta.userid=999",
		"?Meta.UserID=999&Meta.Year=1900",
	} {
		req := &model.GetYearRequest{}
		req.Meta.UserID = sessionUserID // as set by populateUserID from the session

		r := httptest.NewRequest("GET", "/api/v1/state/2026"+qs, nil)
		if err := populateQueryParams(req, r); err != nil {
			t.Fatalf("%s: populateQueryParams returned error: %v", qs, err)
		}
		if req.Meta.UserID != sessionUserID {
			t.Errorf("%s: Meta.UserID was overridden from the query string: got %d, want %d",
				qs, req.Meta.UserID, sessionUserID)
		}
	}
}
