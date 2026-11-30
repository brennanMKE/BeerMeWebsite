package operations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

func TestOrganizersAndAudit(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	key := h.key(h.adminID, apikeys.NewKey{Name: "admin bot", Preset: apikeys.PresetAll})

	var inv admin.OrganizerView
	r := h.do("POST", "/api/v1/admin/organizers", key, map[string]any{"email": "New@Example.com", "name": "New"})
	if r.Code != 201 {
		t.Fatalf("invite = %d %s", r.Code, r.Body)
	}
	r.json(t, &inv)
	if inv.Email != "new@example.com" || inv.Status != "invited" {
		t.Errorf("invited %+v", inv)
	}
	if r := h.do("POST", "/api/v1/admin/organizers", key, map[string]any{"email": "new@example.com"}); r.Code != 409 {
		t.Errorf("invite twice = %d", r.Code)
	}
	if r := h.do("POST", "/api/v1/admin/organizers", key, map[string]any{"email": "not an email"}); r.Code != 400 {
		t.Errorf("bad email = %d", r.Code)
	}
	// The invitation is claimed by the first sign-in with that email.
	if err := auth.SignIn(ctx, h.pool, "", "sub-new", "new@example.com", "New Person"); err != nil {
		t.Fatal(err)
	}
	var list struct{ Items []admin.OrganizerView }
	h.do("GET", "/api/v1/admin/organizers", key, nil).json(t, &list)
	statuses := map[string]string{}
	for _, o := range list.Items {
		statuses[o.Email] = o.Status
	}
	if statuses["new@example.com"] != "active" || len(list.Items) != 3 {
		t.Errorf("organizers %v", statuses)
	}
	// An unclaimed invitation is deleted; you can't remove yourself or the last admin.
	var late admin.OrganizerView
	h.do("POST", "/api/v1/admin/organizers", key, map[string]any{"email": "late@example.com"}).json(t, &late)
	if r := h.do("DELETE", "/api/v1/admin/organizers/"+late.ID, key, nil); r.Code != 200 || !strings.Contains(string(r.Body), "deleted") {
		t.Errorf("withdraw = %d %s", r.Code, r.Body)
	}
	if r := h.do("DELETE", "/api/v1/admin/organizers/"+h.adminID, key, nil); r.Code != 409 {
		t.Errorf("remove yourself = %d", r.Code)
	}
	// Re-inviting a disabled organizer enables them.
	h.do("DELETE", "/api/v1/admin/organizers/"+h.orgID, key, nil)
	if r := h.do("POST", "/api/v1/admin/organizers", key, map[string]any{"email": "helper@example.com"}); r.Code != 201 || !strings.Contains(string(r.Body), `"active"`) {
		t.Errorf("re-invite = %d %s", r.Code, r.Body)
	}

	// The audit log pages newest first and names the key.
	var page struct {
		Items      []admin.AuditEntry
		NextCursor *string
	}
	h.do("GET", "/api/v1/admin/audit?limit=2", key, nil).json(t, &page)
	if len(page.Items) != 2 || page.NextCursor == nil || page.Items[0].Action != "organizer.enabled" ||
		page.Items[0].KeyName != "admin bot" || page.Items[0].Actor != "boss@example.com" || page.Items[0].Detail != nil {
		t.Fatalf("audit page %+v", page)
	}
	var next struct{ Items []admin.AuditEntry }
	h.do("GET", "/api/v1/admin/audit?limit=200&detail=true&cursor="+*page.NextCursor, key, nil).json(t, &next)
	if len(next.Items) == 0 || next.Items[0].ID >= page.Items[1].ID || next.Items[0].Detail == nil {
		t.Errorf("audit page 2 %+v", next.Items[:1])
	}
}
