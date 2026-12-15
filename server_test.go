package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/dupadesk-dpwh-detailed-estimate-builder/internal/dupa"
)

// The constants in these tests are invented for the test. They are not DPWH
// Blue Book values.

func testServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "desk.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, os.DirFS(t.TempDir())), store
}

func do(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	return recorder
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", recorder.Body.String(), err)
	}
	return out
}

func samplePayItem() dupa.PayItem {
	return dupa.PayItem{
		Code: "TEST-01", Name: "Invented item", Unit: "cu.m",
		OutputPerHour: 10 * dupa.QtyScale,
		Resources: []dupa.Resource{
			{Kind: dupa.Labour, Name: "Labourer", Unit: "hr", Count: 2 * dupa.QtyScale, Rate: 10000},
			{Kind: dupa.Material, Name: "Bagged material", Unit: "bag", Count: 2 * dupa.QtyScale, Rate: 25000},
		},
		Source: "test fixture", Edition: "none",
	}
}

// A fresh install must say, on its own face, that the library is empty and
// nothing can be priced yet — not show a working-looking estimate of nought.
func TestFreshStateSaysTheLibraryIsEmpty(t *testing.T) {
	server, _ := testServer(t)
	recorder := do(t, server, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d", recorder.Code)
	}
	state := decode[stateResponse](t, recorder)
	if len(state.Library.Items) != 0 {
		t.Errorf("a fresh install ships %d pay items; it must ship none", len(state.Library.Items))
	}
	if len(state.Ceilings.Brackets) != 0 {
		t.Errorf("a fresh install ships %d ceiling brackets; it must ship none", len(state.Ceilings.Brackets))
	}
	if !state.Readiness.Blocked {
		t.Error("a fresh install does not report itself as blocked")
	}
	if !strings.Contains(strings.Join(state.Readiness.Reasons, " "), "pay-item library is empty") {
		t.Errorf("the readiness answer does not say the library is empty: %v", state.Readiness.Reasons)
	}
	for name, notice := range map[string]string{
		"layout":   state.Notices.Layout,
		"rounding": state.Notices.Rounding,
		"draft":    state.Notices.Draft,
	} {
		if strings.TrimSpace(notice) == "" {
			t.Errorf("the interface is not given the %s notice to show", name)
		}
	}
	if !strings.Contains(state.Notices.Layout, "NOT the DPWH prescribed") {
		t.Error("the layout notice the interface shows does not say the layout is this tool's own")
	}
}

// The round trip a real estimator makes: load a pay item, set the markups and
// ceilings, put a quantity in the bill, and get an abstract that reconciles.
func TestFullRoundTrip(t *testing.T) {
	server, _ := testServer(t)

	if recorder := do(t, server, "PUT", "/api/pay-item", samplePayItem()); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/pay-item = %d: %s", recorder.Code, recorder.Body)
	}
	if recorder := do(t, server, "PUT", "/api/ceiling", dupa.CeilingBracket{
		UpTo: 0, OCMBp: 1500, ProfitBp: 1000, Source: "test fixture",
	}); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/ceiling = %d: %s", recorder.Code, recorder.Body)
	}
	if recorder := do(t, server, "PUT", "/api/estimate", estimateRequest{
		Project: "Test road", ContractAmount: 400_000_00,
		Markups: dupa.Markups{Base: dupa.OnDirect, OCMBp: 1000, ProfitBp: 800},
	}); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/estimate = %d: %s", recorder.Code, recorder.Body)
	}
	if recorder := do(t, server, "PUT", "/api/bill-item", dupa.Request{
		Code: "TEST-01", Quantity: 100 * dupa.QtyScale, Unit: "cu.m",
	}); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/bill-item = %d: %s", recorder.Code, recorder.Body)
	}

	abstract := decode[dupa.Abstract](t, do(t, server, "GET", "/api/abstract", nil))
	if len(abstract.Rows) != 1 || !abstract.Rows[0].Priced {
		t.Fatalf("the bill line was not priced: %+v", abstract.Flags)
	}
	// 2 x 10 hr x 100 = 2,000 labour; 200 bags x 250 = 50,000 materials;
	// direct 52,000; OCM 5,200; profit 4,160; total 61,360; / 100 = 613.60.
	if abstract.Rows[0].UnitPrice != 61360 {
		t.Errorf("unit price = %s, want 613.60", dupa.FormatPeso(abstract.Rows[0].UnitPrice))
	}
	if abstract.Total != abstract.SumExtended() {
		t.Error("the abstract total is not the sum of its rows")
	}
	// It is still a DRAFT: nobody has verified the constants.
	if !abstract.Draft {
		t.Error("an estimate on unverified constants is not a draft")
	}

	// Verifying the item is what moves it out of draft.
	if recorder := do(t, server, "PUT", "/api/pay-item/verified",
		verifyRequest{Code: "TEST-01", Verified: true}); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/pay-item/verified = %d: %s", recorder.Code, recorder.Body)
	}
	if recorder := do(t, server, "PUT", "/api/library",
		librarySettingsRequest{Edition: "my own copy, 2nd"}); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/library = %d: %s", recorder.Code, recorder.Body)
	}
	abstract = decode[dupa.Abstract](t, do(t, server, "GET", "/api/abstract", nil))
	if abstract.Draft {
		t.Errorf("a verified, complete, in-ceiling estimate is still a draft: %+v", abstract.Flags)
	}
}

// The state survives a restart: the desk is one file and the file is the truth.
func TestStatePersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(store, os.DirFS(t.TempDir()))
	if recorder := do(t, server, "PUT", "/api/pay-item", samplePayItem()); recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/pay-item = %d: %s", recorder.Code, recorder.Body)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	reopened.Read(func(d *dupa.Desk) { _, found = d.Library.Find("TEST-01") })
	if !found {
		t.Error("the pay item did not survive a restart")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is mode %o; a contractor's live bid rates must be owner-readable only", mode)
	}
}

// A pay item without its source is refused at the API boundary, not only in the
// interface.
func TestAPIRefusesAnUnattributedPayItem(t *testing.T) {
	server, _ := testServer(t)
	item := samplePayItem()
	item.Source = ""
	recorder := do(t, server, "PUT", "/api/pay-item", item)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("an unattributed pay item was accepted with %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "needs a source") {
		t.Errorf("the refusal does not explain itself: %s", recorder.Body)
	}
}

// An imported library comes in unverified whatever the file claims.
func TestImportedLibraryComesInUnverified(t *testing.T) {
	server, _ := testServer(t)
	item := samplePayItem()
	item.Verified = true // the file claims it is checked
	raw, err := json.Marshal(dupa.Library{Edition: "someone else's", Items: []dupa.PayItem{item}})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/pay-items.json", bytes.NewReader(raw))
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("POST /api/pay-items.json = %d: %s", recorder.Code, recorder.Body)
	}
	report := decode[importResponse](t, recorder)
	if report.Items != 1 {
		t.Fatalf("imported %d items", report.Items)
	}
	state := decode[stateResponse](t, do(t, server, "GET", "/api/state", nil))
	if state.Library.Items[0].Verified {
		t.Error("an imported pay item came in verified; a file cannot confirm its own constants")
	}
	if len(report.Warnings) == 0 || !strings.Contains(strings.Join(report.Warnings, " "), "UNVERIFIED") {
		t.Errorf("the import report does not say the items came in unverified: %v", report.Warnings)
	}
}

// A library file whose items are all unattributed is refused outright rather
// than silently loading nothing and reporting success.
func TestImportOfAnUnusableLibraryFails(t *testing.T) {
	server, _ := testServer(t)
	item := samplePayItem()
	item.Edition = ""
	raw, err := json.Marshal(dupa.Library{Items: []dupa.PayItem{item}})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/pay-items.json", bytes.NewReader(raw))
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("an unusable library imported with %d: %s", recorder.Code, recorder.Body)
	}
}

// The downloads carry the layout notice. The interface is not the only place it
// can be read, because a printed sheet leaves the interface behind.
func TestDownloadsCarryTheNotices(t *testing.T) {
	server, _ := testServer(t)
	if recorder := do(t, server, "PUT", "/api/pay-item", samplePayItem()); recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body)
	}
	if recorder := do(t, server, "PUT", "/api/estimate", estimateRequest{
		Project: "Test road", ContractAmount: 400_000_00,
		Markups: dupa.Markups{Base: dupa.OnDirect, OCMBp: 1000, ProfitBp: 800},
	}); recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body)
	}
	if recorder := do(t, server, "PUT", "/api/bill-item", dupa.Request{
		Code: "TEST-01", Quantity: 100 * dupa.QtyScale, Unit: "cu.m",
	}); recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body)
	}

	for _, path := range []string{"/api/abstract.txt", "/api/abstract.csv"} {
		recorder := do(t, server, "GET", path, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, recorder.Code)
		}
		flat := strings.Join(strings.Fields(recorder.Body.String()), " ")
		if !strings.Contains(flat, "NOT the DPWH prescribed DUPA form") {
			t.Errorf("%s does not carry the layout notice", path)
		}
		if !strings.Contains(flat, dupa.DraftStamp) {
			t.Errorf("%s is not stamped draft despite unverified constants", path)
		}
		if recorder.Header().Get("Content-Disposition") == "" {
			t.Errorf("%s is not sent as a download", path)
		}
	}
}

// An unknown pay item asked about on the spot reports the miss and no price.
func TestAnalysisOfAnUnknownPayItemReportsTheMiss(t *testing.T) {
	server, _ := testServer(t)
	recorder := do(t, server, "GET", "/api/analysis?code=NOPE&quantity=100&unit=cu.m", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/analysis = %d: %s", recorder.Code, recorder.Body)
	}
	analysis := decode[dupa.Analysis](t, recorder)
	if analysis.Priced {
		t.Fatal("an unknown pay item was priced")
	}
	if !strings.Contains(recorder.Body.String(), "no Blue Book data") {
		t.Errorf("the miss was not reported as a miss: %s", recorder.Body)
	}
}

func TestBadInputsAreRefusedWithAReason(t *testing.T) {
	server, _ := testServer(t)
	cases := []struct {
		name   string
		method string
		path   string
		body   any
		status int
	}{
		{"a quantity that is not a number", "GET", "/api/analysis?code=X&quantity=abc", nil, http.StatusBadRequest},
		{"a quantity with four decimals", "GET", "/api/analysis?code=X&quantity=1.2345", nil, http.StatusBadRequest},
		{"an unknown markup basis", "PUT", "/api/estimate", estimateRequest{Markups: dupa.Markups{Base: "whatever"}}, http.StatusBadRequest},
		{"a negative markup", "PUT", "/api/estimate", estimateRequest{Markups: dupa.Markups{Base: dupa.OnDirect, OCMBp: -1}}, http.StatusBadRequest},
		{"a negative contract amount", "PUT", "/api/estimate", estimateRequest{Markups: dupa.Markups{Base: dupa.OnDirect}, ContractAmount: -1}, http.StatusBadRequest},
		{"a ceiling bracket with no source", "PUT", "/api/ceiling", dupa.CeilingBracket{UpTo: 100, OCMBp: 1500, ProfitBp: 1000}, http.StatusBadRequest},
		{"a bill line with no pay item number", "PUT", "/api/bill-item", dupa.Request{Quantity: 1000}, http.StatusBadRequest},
		{"deleting a pay item that is not there", "DELETE", "/api/pay-item?code=NOPE", nil, http.StatusNotFound},
		{"deleting a bill line that is not there", "DELETE", "/api/bill-item?code=NOPE", nil, http.StatusNotFound},
		{"deleting a ceiling bracket that is not there", "DELETE", "/api/ceiling?upTo=1000", nil, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			recorder := do(t, server, c.method, c.path, c.body)
			if recorder.Code != c.status {
				t.Fatalf("got %d, want %d: %s", recorder.Code, c.status, recorder.Body)
			}
			var payload map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("the refusal is not JSON: %s", recorder.Body)
			}
			if strings.TrimSpace(payload["error"]) == "" {
				t.Errorf("the refusal carries no reason: %s", recorder.Body)
			}
		})
	}
}

// A corrupt data file must stop the tool at startup rather than quietly
// starting with an empty desk, which would look exactly like a fresh install.
func TestCorruptDataFileRefusesToOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file opened as an empty desk; the estimator would not know their work was gone")
	}
}
