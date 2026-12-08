package operations_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

func TestOrganizersAndAudit(t *testing.T) {
	h := setup(t)
	key := h.key(h.adminID, apikeys.NewKey{Name: "admin bot", Preset: apikeys.PresetAll})

	// Email invitations are gone.
	if r := h.do("POST", "/api/v1/admin/organizers", key, map[string]any{"email": "new@example.com"}); r.Code != 405 && r.Code != 404 {
		t.Errorf("invite by email = %d %s", r.Code, r.Body)
	}

	// Organizers are listed by name; no email address leaves the server.
	r := h.do("GET", "/api/v1/admin/organizers", key, nil)
	if strings.Contains(string(r.Body), "@") || strings.Contains(string(r.Body), "email") {
		t.Errorf("organizers list carries an email: %s", r.Body)
	}
	var list struct{ Items []admin.OrganizerView }
	r.json(t, &list)
	if len(list.Items) != 2 || list.Items[0].Name != "boss" {
		t.Errorf("organizers %+v", list.Items)
	}

	// You can't remove yourself or the last admin; removing disables.
	if r := h.do("DELETE", "/api/v1/admin/organizers/"+h.adminID, key, nil); r.Code != 409 {
		t.Errorf("remove yourself = %d", r.Code)
	}
	if r := h.do("DELETE", "/api/v1/admin/organizers/"+h.orgID, key, nil); r.Code != 200 || !strings.Contains(string(r.Body), "disabled") {
		t.Errorf("remove = %d %s", r.Code, r.Body)
	}

	// The audit log pages newest first, names the key, and names people.
	var page struct {
		Items      []admin.AuditEntry
		NextCursor *string
	}
	h.do("GET", "/api/v1/admin/audit?limit=1", key, nil).json(t, &page)
	if len(page.Items) != 1 || page.NextCursor == nil || page.Items[0].Action != "organizer.disabled" ||
		page.Items[0].KeyName != "admin bot" || page.Items[0].Actor != "boss" || page.Items[0].Detail != nil {
		t.Fatalf("audit page %+v", page)
	}
}

func TestInvites(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	boss, helper := "session:"+h.adminID, "session:"+h.orgID
	key := h.key(h.adminID, apikeys.NewKey{Name: "admin bot", Preset: apikeys.PresetAll})

	newInvite := func(body map[string]any) admin.CreatedInvite {
		t.Helper()
		r := h.do("POST", "/api/v1/admin/invites", boss, body)
		if r.Code != 201 {
			t.Fatalf("create invite = %d %s", r.Code, r.Body)
		}
		var c admin.CreatedInvite
		r.json(t, &c)
		return c
	}
	code := func(c admin.CreatedInvite) string {
		_, after, _ := strings.Cut(c.URL, "/join/")
		return after
	}

	// Only an admin's browser session makes or revokes invites.
	if r := h.do("POST", "/api/v1/admin/invites", key, map[string]any{}); r.Code != 403 {
		t.Errorf("create with a key = %d", r.Code)
	}
	if r := h.do("POST", "/api/v1/admin/invites", helper, map[string]any{}); r.Code != 403 {
		t.Errorf("create as a non-admin = %d %s", r.Code, r.Body)
	}
	for _, bad := range []map[string]any{{"days": 31}, {"days": -1}, {"note": "ada@example.com"}, {"note": strings.Repeat("x", 201)}} {
		if r := h.do("POST", "/api/v1/admin/invites", boss, bad); r.Code != 400 {
			t.Errorf("create %v = %d", bad, r.Code)
		}
	}

	inv := newInvite(map[string]any{"note": "Ada"})
	if !strings.HasPrefix(inv.URL, h.srv.URL+"/join/") || len(code(inv)) < 30 || inv.Invite.Status != "open" ||
		inv.Invite.CreatedBy != "boss" || inv.Invite.IsAdmin {
		t.Fatalf("invite %+v", inv)
	}
	var stored []byte
	h.pool.QueryRow(ctx, `SELECT token_hash FROM organizer_invites WHERE id = $1`, inv.Invite.ID).Scan(&stored)
	if strings.Contains(string(stored), code(inv)) {
		t.Error("the code is stored in the clear")
	}

	// The join page's view of it names the inviter, not an address.
	info, err := auth.LookupInvite(ctx, h.pool, code(inv))
	if err != nil || info.Inviter != "boss" || info.Note != "Ada" {
		t.Errorf("lookup = %+v %v", info, err)
	}
	if _, err := auth.LookupInvite(ctx, h.pool, "nope"); err != auth.ErrInviteInvalid {
		t.Errorf("lookup unknown = %v", err)
	}

	// Someone signed in redeems it and becomes an organizer, once.
	if res, err := auth.RedeemInvite(ctx, h.pool, code(inv), "sub-ada", "Ada@Example.com", "Ada L"); err != nil || res != auth.Joined {
		t.Fatalf("redeem = %v %v", res, err)
	}
	var adaID string
	var adaAdmin bool
	if err := h.pool.QueryRow(ctx, `SELECT id, is_admin FROM organizers WHERE subject = 'sub-ada'`).Scan(&adaID, &adaAdmin); err != nil || adaAdmin {
		t.Fatalf("ada: %v admin=%v", err, adaAdmin)
	}
	if _, err := auth.RedeemInvite(ctx, h.pool, code(inv), "sub-eve", "eve@example.com", "Eve"); err != auth.ErrInviteInvalid {
		t.Errorf("redeem a used invite = %v", err)
	}
	var invs struct{ Items []admin.InviteView }
	h.do("GET", "/api/v1/admin/invites", key, nil).json(t, &invs)
	if len(invs.Items) != 1 || invs.Items[0].Status != "used" || invs.Items[0].UsedBy != "Ada L" {
		t.Errorf("invites %+v", invs.Items)
	}

	// An organizer who already has what an invite gives doesn't spend it;
	// an admin invite makes an organizer an admin, and is spent.
	plain := newInvite(nil)
	if res, err := auth.RedeemInvite(ctx, h.pool, code(plain), "sub-ada", "ada@example.com", "Ada L"); err != nil || res != auth.Already {
		t.Errorf("redeem when already an organizer = %v %v", res, err)
	}
	adminInv := newInvite(map[string]any{"isAdmin": true})
	if res, err := auth.RedeemInvite(ctx, h.pool, code(adminInv), "sub-ada", "ada@example.com", ""); err != nil || res != auth.MadeAdmin {
		t.Errorf("admin invite = %v %v", res, err)
	}
	h.pool.QueryRow(ctx, `SELECT is_admin FROM organizers WHERE id = $1`, adaID).Scan(&adaAdmin)
	if !adaAdmin {
		t.Error("the admin invite did not make Ada an admin")
	}

	// A revoked invite stops at once; revoking a used one is refused.
	if r := h.do("DELETE", "/api/v1/admin/invites/"+plain.Invite.ID, key, nil); r.Code != 403 {
		t.Errorf("revoke with a key = %d", r.Code)
	}
	if r := h.do("DELETE", "/api/v1/admin/invites/"+plain.Invite.ID, boss, nil); r.Code != 200 || !strings.Contains(string(r.Body), `"revoked"`) {
		t.Errorf("revoke = %d %s", r.Code, r.Body)
	}
	if _, err := auth.RedeemInvite(ctx, h.pool, code(plain), "sub-eve", "eve@example.com", "Eve"); err != auth.ErrInviteInvalid {
		t.Errorf("redeem a revoked invite = %v", err)
	}
	if r := h.do("DELETE", "/api/v1/admin/invites/"+inv.Invite.ID, boss, nil); r.Code != 409 {
		t.Errorf("revoke a used invite = %d", r.Code)
	}

	// Expired, or made by someone who is no longer an admin: refused.
	old := newInvite(nil)
	h.pool.Exec(ctx, `UPDATE organizer_invites SET expires_at = now() - interval '1 minute' WHERE id = $1`, old.Invite.ID)
	if _, err := auth.RedeemInvite(ctx, h.pool, code(old), "sub-eve", "eve@example.com", "Eve"); err != auth.ErrInviteInvalid {
		t.Errorf("redeem an expired invite = %v", err)
	}
	orphan := newInvite(nil)
	h.pool.Exec(ctx, `UPDATE organizers SET is_admin = false WHERE id = $1`, h.adminID)
	if _, err := auth.LookupInvite(ctx, h.pool, code(orphan)); err != auth.ErrInviteInvalid {
		t.Errorf("lookup after the creator stopped being an admin = %v", err)
	}
	h.pool.Exec(ctx, `UPDATE organizers SET is_admin = true WHERE id = $1`, h.adminID)

	// A disabled organizer is enabled again by an invite.
	h.do("DELETE", "/api/v1/admin/organizers/"+h.orgID, boss, nil)
	back := newInvite(nil)
	if res, err := auth.RedeemInvite(ctx, h.pool, code(back), "helper@example.com", "helper@example.com", ""); err != nil || res != auth.Joined {
		t.Errorf("re-enable = %v %v", res, err)
	}

	// Two people racing for one link: exactly one gets in.
	race := newInvite(nil)
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sub := "sub-racer-" + string(rune('a'+i))
			_, results[i] = auth.RedeemInvite(ctx, h.pool, code(race), sub, sub+"@example.com", "Racer")
		}(i)
	}
	wg.Wait()
	won := 0
	for _, err := range results {
		switch err {
		case nil:
			won++
		case auth.ErrInviteInvalid:
		default:
			t.Errorf("racer: %v", err)
		}
	}
	var racers int
	h.pool.QueryRow(ctx, `SELECT count(*) FROM organizers WHERE subject LIKE 'sub-racer-%'`).Scan(&racers)
	if won != 1 || racers != 1 {
		t.Errorf("race: %d won, %d organizers", won, racers)
	}
}
