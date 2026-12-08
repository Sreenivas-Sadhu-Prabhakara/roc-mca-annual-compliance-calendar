package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/roc-mca-annual-compliance-calendar/internal/mca"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>t</title>")}}
	return NewServer(store, ui), store
}

func do(t *testing.T, s *Server, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	out := map[string]any{}
	if strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s returned %d with unreadable JSON: %s", method, path, rec.Code, rec.Body.String())
		}
	}
	return rec, out
}

func addEntity(t *testing.T, s *Server, name, kind, incorporated string, extra map[string]any) string {
	t.Helper()
	payload := map[string]any{"name": name, "kind": kind, "incorporatedOn": incorporated}
	for k, v := range extra {
		payload[k] = v
	}
	rec, out := do(t, s, "PUT", "/api/entity", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("adding %s: %d %s", name, rec.Code, rec.Body.String())
	}
	id, _ := out["id"].(string)
	if id == "" {
		t.Fatalf("no id came back for %s: %v", name, out)
	}
	return id
}

func TestTheInterfaceIsServedAndTheHeadersAreSet(t *testing.T) {
	s, _ := newTestServer(t)
	rec, _ := do(t, s, "GET", "/", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff is not set")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the register could be cached")
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("the referrer policy is not set")
	}
}

func TestStateCarriesEverythingThePageNeedsAndNothingItHasToWorkOut(t *testing.T) {
	s, _ := newTestServer(t)
	addEntity(t, s, "Acme Widgets Private Limited", "private", "2019-06-01", map[string]any{"dinHolders": 2})

	rec, out := do(t, s, "GET", "/api/state?asOf=2026-12-08", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d %s", rec.Code, rec.Body.String())
	}
	for _, key := range []string{"today", "dataFile", "practice", "tiers", "entities", "forms", "kinds", "rates", "defaults"} {
		if _, ok := out[key]; !ok {
			t.Errorf("/api/state has no %q", key)
		}
	}
	entities := out["entities"].([]any)
	if len(entities) != 1 {
		t.Fatalf("%d entities", len(entities))
	}
	entity := entities[0].(map[string]any)
	// The financial years come from the server, so the page carries no second
	// copy of the s.2(41) rules.
	years := entity["fyLabels"].([]any)
	if len(years) < 7 {
		t.Errorf("fyLabels = %v", years)
	}
	if entity["defaultFY"] != "2025-26" {
		t.Errorf("defaultFY = %v, want 2025-26", entity["defaultFY"])
	}
	// Every rate arrives with its default beside it and the note that says to
	// check it.
	for _, raw := range out["rates"].([]any) {
		rate := raw.(map[string]any)
		if rate["note"] == "" {
			t.Errorf("%v has no fee note", rate["form"])
		}
		if _, ok := rate["default"]; !ok {
			t.Errorf("%v has no default beside it", rate["form"])
		}
	}
}

func TestTheWholeRoundTripOfRecordingAFiling(t *testing.T) {
	s, store := newTestServer(t)
	id := addEntity(t, s, "Acme Widgets Private Limited", "private", "2019-06-01", map[string]any{"dinHolders": 2})

	// The calendar for the closed year shows AOC-4 overdue with a fee.
	rec, _ := do(t, s, "GET", "/api/calendar?entity="+id+"&fy=2025-26&asOf=2026-12-08", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/calendar = %d %s", rec.Code, rec.Body.String())
	}
	var cal mca.Calendar
	if err := json.Unmarshal(rec.Body.Bytes(), &cal); err != nil {
		t.Fatalf("decoding the calendar: %v", err)
	}
	var aoc mca.Item
	for _, item := range cal.Items {
		if item.Form == mca.FormAOC4 {
			aoc = item
		}
	}
	if aoc.State != mca.StateOverdue || aoc.Exposure.Amount == 0 {
		t.Fatalf("AOC-4 came back as %s with %s", aoc.State, aoc.Exposure.Amount)
	}

	// Tick a line of its checklist.
	rec, _ = do(t, s, "PUT", "/api/checklist", map[string]any{
		"entity": id, "form": "AOC-4", "period": "2025-26", "index": 0, "done": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/checklist = %d %s", rec.Code, rec.Body.String())
	}

	// Record it as filed, late.
	rec, _ = do(t, s, "PUT", "/api/filing", map[string]any{
		"entity": id, "form": "AOC-4", "period": "2025-26",
		"status": "filed", "on": "2026-11-28", "srn": "X12345678"})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/filing = %d %s", rec.Code, rec.Body.String())
	}

	rec, _ = do(t, s, "GET", "/api/calendar?entity="+id+"&fy=2025-26&asOf=2026-12-08", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &cal); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	for _, item := range cal.Items {
		if item.Form != mca.FormAOC4 {
			continue
		}
		if item.State != mca.StateFiledLate {
			t.Errorf("after filing, AOC-4 is %s", item.State)
		}
		if item.SRN != "X12345678" {
			t.Errorf("the SRN was lost: %q", item.SRN)
		}
		// The checklist tick survived being marked filed.
		if item.Ready != 1 {
			t.Errorf("ready = %d, want the tick to survive", item.Ready)
		}
		// 29 October to 28 November is thirty days at the default ₹100.
		if item.Exposure.Amount != mca.FromRupees(3000) {
			t.Errorf("the fee came out at %s, want 3,000.00", item.Exposure.Amount)
		}
	}

	// It is on disk, not only in memory.
	if _, err := os.Stat(store.Path()); err != nil {
		t.Errorf("the data file was not written: %v", err)
	}

	// Clearing the record puts it back.
	rec, _ = do(t, s, "DELETE", "/api/filing?entity="+id+"&form=AOC-4&period=2025-26", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/filing = %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = do(t, s, "DELETE", "/api/filing?entity="+id+"&form=AOC-4&period=2025-26", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("clearing a record twice = %d, want 404", rec.Code)
	}
}

func TestRecordingTheMeetingMovesTwoDeadlinesThroughTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	id := addEntity(t, s, "Acme", "private", "2019-06-01", nil)

	due := func() (string, string) {
		rec, _ := do(t, s, "GET", "/api/calendar?entity="+id+"&fy=2025-26&asOf=2026-12-08", nil)
		var cal mca.Calendar
		if err := json.Unmarshal(rec.Body.Bytes(), &cal); err != nil {
			t.Fatalf("decoding: %v", err)
		}
		var aoc, mgt string
		for _, item := range cal.Items {
			if item.Form == mca.FormAOC4 {
				aoc = item.DueOn.String()
			}
			if item.Form == mca.FormMGT7 {
				mgt = item.DueOn.String()
			}
		}
		return aoc, mgt
	}

	aoc, mgt := due()
	if aoc != "2026-10-29" || mgt != "2026-11-28" {
		t.Fatalf("before the meeting: AOC-4 %s, MGT-7 %s", aoc, mgt)
	}
	rec, _ := do(t, s, "PUT", "/api/filing", map[string]any{
		"entity": id, "form": "AGM", "period": "2025-26", "status": "filed", "on": "2026-08-15"})
	if rec.Code != http.StatusOK {
		t.Fatalf("recording the meeting: %d %s", rec.Code, rec.Body.String())
	}
	aoc, mgt = due()
	if aoc != "2026-09-13" || mgt != "2026-10-13" {
		t.Errorf("after a 15 August meeting: AOC-4 %s, MGT-7 %s", aoc, mgt)
	}
}

func TestBadRequestsAreRefusedWithAMessageAPersonCanRead(t *testing.T) {
	s, _ := newTestServer(t)
	id := addEntity(t, s, "Acme", "private", "2019-06-01", nil)

	cases := []struct {
		method, path string
		body         any
		want         int
	}{
		{"GET", "/api/state?asOf=2026-02-30", nil, http.StatusBadRequest},
		{"GET", "/api/calendar", nil, http.StatusBadRequest},
		{"GET", "/api/calendar?entity=nobody", nil, http.StatusBadRequest},
		{"GET", "/api/calendar?entity=" + id + "&fy=1999-00", nil, http.StatusBadRequest},
		{"GET", "/api/agenda?within=-4", nil, http.StatusBadRequest},
		{"GET", "/api/agenda?within=notanumber", nil, http.StatusBadRequest},
		{"PUT", "/api/entity", map[string]any{"name": "No Date", "kind": "private"}, http.StatusBadRequest},
		{"PUT", "/api/entity", map[string]any{"name": "Odd", "kind": "trust", "incorporatedOn": "2020-04-01"}, http.StatusBadRequest},
		{"PUT", "/api/entity", map[string]any{"name": "X", "kind": "private", "incorporatedOn": "2020-04-01", "bogus": 1}, http.StatusBadRequest},
		{"DELETE", "/api/entity", nil, http.StatusBadRequest},
		{"DELETE", "/api/entity?id=nobody", nil, http.StatusNotFound},
		{"PUT", "/api/filing", map[string]any{"entity": id, "form": "AOC-4", "period": "2025-26", "status": "filed"}, http.StatusBadRequest},
		{"PUT", "/api/filing", map[string]any{"entity": id, "form": "LLP Form 8", "period": "2025-26", "status": "pending"}, http.StatusBadRequest},
		{"PUT", "/api/checklist", map[string]any{"entity": id, "form": "AOC-4", "period": "2025-26", "index": 99, "done": true}, http.StatusBadRequest},
		{"DELETE", "/api/filing?entity=" + id + "&form=NOPE&period=2025-26", nil, http.StatusBadRequest},
		{"PUT", "/api/settings", map[string]any{"tiers": map[string]int{"noticeDays": -1}}, http.StatusBadRequest},
		{"PUT", "/api/settings", map[string]any{"rates": map[string]int{"NOT-A-FORM": 100}}, http.StatusBadRequest},
	}
	for _, c := range cases {
		rec, out := do(t, s, c.method, c.path, c.body)
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d (%s)", c.method, c.path, rec.Code, c.want, rec.Body.String())
			continue
		}
		if message, _ := out["error"].(string); strings.TrimSpace(message) == "" {
			t.Errorf("%s %s came back with no message", c.method, c.path)
		}
	}
}

func TestSettingsSaveAndDroppingAnOverride(t *testing.T) {
	s, store := newTestServer(t)
	rec, _ := do(t, s, "PUT", "/api/settings", map[string]any{
		"practice": map[string]string{"name": "Rao & Associates", "contact": "cs@example.invalid"},
		"tiers":    map[string]int{"noticeDays": 90, "warnDays": 45, "urgentDays": 10},
		"rates":    map[string]int{"AOC-4": 25000},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d %s", rec.Code, rec.Body.String())
	}
	store.Read(func(r *mca.Register) {
		if r.Tiers != (mca.Tiers{NoticeDays: 90, WarnDays: 45, UrgentDays: 10}) {
			t.Errorf("tiers = %+v", r.Tiers)
		}
		if r.Rates[mca.FormAOC4] != mca.FromRupees(250) {
			t.Errorf("the override did not save: %v", r.Rates)
		}
		if r.Practice.Name != "Rao & Associates" {
			t.Errorf("practice = %+v", r.Practice)
		}
	})

	// Putting a rate back to the shipped default drops the override, so a
	// later correction to the default still reaches the user.
	form, _ := mca.FormByCode(mca.FormAOC4)
	rec, _ = do(t, s, "PUT", "/api/settings", map[string]any{
		"rates": map[string]int64{"AOC-4": int64(form.DefaultFee)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d %s", rec.Code, rec.Body.String())
	}
	store.Read(func(r *mca.Register) {
		if _, ok := r.Rates[mca.FormAOC4]; ok {
			t.Errorf("the override survived being set back to the default: %v", r.Rates)
		}
	})
}

func TestTheExportsComeOutAsFiles(t *testing.T) {
	s, _ := newTestServer(t)
	id := addEntity(t, s, "Acme", "private", "2019-06-01", map[string]any{"dinHolders": 2})

	for _, c := range []struct{ path, mime, filename string }{
		{"/api/calendar.csv?entity=" + id + "&fy=2025-26&asOf=2026-12-08", "text/csv", "compliance-calendar.csv"},
		{"/api/agenda.csv?asOf=2026-12-08", "text/csv", "compliance-calendar.csv"},
		{"/api/entities.csv?asOf=2026-12-08", "text/csv", "entity-register.csv"},
		{"/api/agenda.ics?asOf=2026-12-08", "text/calendar", "compliance-calendar.ics"},
	} {
		rec, _ := do(t, s, "GET", c.path, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d", c.path, rec.Code)
			continue
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), c.mime) {
			t.Errorf("GET %s served %q", c.path, rec.Header().Get("Content-Type"))
		}
		if !strings.Contains(rec.Header().Get("Content-Disposition"), c.filename) {
			t.Errorf("GET %s is not offered as %s", c.path, c.filename)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("GET %s came back empty", c.path)
		}
	}
	// The .ics has to be a calendar, and the .csv a header plus rows.
	rec, _ := do(t, s, "GET", "/api/agenda.ics?asOf=2026-12-08", nil)
	if !strings.HasPrefix(rec.Body.String(), "BEGIN:VCALENDAR") {
		t.Error("the .ics does not begin as a calendar")
	}
	rec, _ = do(t, s, "GET", "/api/agenda.csv?asOf=2026-12-08", nil)
	if lines := strings.Count(strings.TrimSpace(rec.Body.String()), "\n"); lines < 3 {
		t.Errorf("the agenda CSV has only %d rows beyond its header", lines)
	}
}

func TestThePortfolioAndAgendaOverTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	addEntity(t, s, "Acme Widgets Private Limited", "private", "2019-06-01", map[string]any{"dinHolders": 2})
	addEntity(t, s, "Beta Partners LLP", "llp", "2020-04-10", map[string]any{"dinHolders": 2})

	rec, out := do(t, s, "GET", "/api/portfolio?asOf=2026-12-08", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/portfolio = %d %s", rec.Code, rec.Body.String())
	}
	rows := out["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	if exposure, _ := out["exposure"].(float64); exposure <= 0 {
		t.Errorf("two untouched clients carry no exposure: %v", out["exposure"])
	}
	if perDay, _ := out["perDay"].(float64); perDay <= 0 {
		t.Errorf("the exposure is not growing: %v", out["perDay"])
	}

	rec, out = do(t, s, "GET", "/api/agenda?asOf=2026-12-08&within=0", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/agenda = %d", rec.Code)
	}
	if len(out["items"].([]any)) == 0 {
		t.Error("the agenda is empty with two untouched clients")
	}
}

func TestAnEntityIsRemovedWithItsFilings(t *testing.T) {
	s, store := newTestServer(t)
	id := addEntity(t, s, "Acme", "private", "2019-06-01", nil)
	if rec, _ := do(t, s, "PUT", "/api/filing", map[string]any{
		"entity": id, "form": "AOC-4", "period": "2025-26", "status": "filed", "on": "2026-10-01"}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/filing = %d", rec.Code)
	}
	if rec, _ := do(t, s, "DELETE", "/api/entity?id="+url.QueryEscape(id), nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/entity = %d", rec.Code)
	}
	store.Read(func(r *mca.Register) {
		if len(r.Entities) != 0 || len(r.Filings) != 0 {
			t.Errorf("%d entities and %d filings survived", len(r.Entities), len(r.Filings))
		}
	})
}

func TestEditingAnEntityKeepsItsFilings(t *testing.T) {
	s, store := newTestServer(t)
	id := addEntity(t, s, "Acme", "private", "2019-06-01", nil)
	if rec, _ := do(t, s, "PUT", "/api/filing", map[string]any{
		"entity": id, "form": "AOC-4", "period": "2025-26", "status": "filed", "on": "2026-10-01"}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/filing = %d", rec.Code)
	}
	// Renaming an entity must not orphan what is recorded against it, which
	// is why the id is derived once and then kept.
	rec, out := do(t, s, "PUT", "/api/entity", map[string]any{
		"id": id, "name": "Acme Widgets Private Limited", "kind": "private",
		"incorporatedOn": "2019-06-01", "smallCompany": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("editing: %d %s", rec.Code, rec.Body.String())
	}
	if out["id"] != id {
		t.Errorf("the id changed on a rename: %v", out["id"])
	}
	store.Read(func(r *mca.Register) {
		if len(r.Filings) != 1 {
			t.Errorf("%d filings survived the rename", len(r.Filings))
		}
		if !r.Entities[0].SmallCompany {
			t.Error("the edit did not land")
		}
	})
	// A small company files the abridged return from then on.
	rec, _ = do(t, s, "GET", "/api/calendar?entity="+id+"&fy=2025-26&asOf=2026-12-08", nil)
	if !strings.Contains(rec.Body.String(), "MGT-7A") {
		t.Error("after the edit the calendar still shows the full annual return")
	}
}
