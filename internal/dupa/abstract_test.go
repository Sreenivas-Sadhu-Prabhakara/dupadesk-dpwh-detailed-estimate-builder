package dupa

import (
	"strings"
	"testing"
)

func testEstimate(items ...Request) Estimate {
	return Estimate{
		Project:        "Test project",
		Reference:      "TEST-BID-1",
		ContractAmount: 400_000_00,
		Markups:        Markups{Base: OnDirect, OCMBp: 1000, ProfitBp: 800},
		Items:          items,
	}
}

// The abstract total is the sum of the extended amounts and nothing else. This
// is the single property a bid stands or falls on.
func TestAbstractTotalIsTheSumOfTheExtendedAmounts(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
		Request{Code: "TEST-MAT", Quantity: 250 * QtyScale, Unit: "sq.m"},
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"}, // a duplicate code is still a row
	))

	var sum Centavos
	for _, row := range abstract.Rows {
		if !row.Priced {
			t.Fatalf("row %s was not priced: %v", row.Code, row.Analysis.Flags)
		}
		sum += row.Extended
	}
	if abstract.Total != sum {
		t.Errorf("total = %s but the rows add up to %s", FormatPeso(abstract.Total), FormatPeso(sum))
	}
	if !abstract.Reconciles() {
		t.Error("the abstract does not reconcile with itself")
	}
	if abstract.PricedItems != 3 || abstract.UnpricedItems != 0 {
		t.Errorf("priced %d, unpriced %d; want 3 and 0", abstract.PricedItems, abstract.UnpricedItems)
	}
	if !abstract.Complete {
		t.Error("an abstract with every item priced is not marked complete")
	}
}

// The subtotals are the sums of the rows' own subtotals, so the sheet can be
// read down the direct-cost column as well as across.
func TestAbstractSubtotalsSumTheRows(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
		Request{Code: "TEST-MAT", Quantity: 250 * QtyScale, Unit: "sq.m"},
	))
	var direct, ocm, profit Centavos
	for _, row := range abstract.Rows {
		direct += row.Analysis.Direct
		ocm += row.Analysis.OCM
		profit += row.Analysis.Profit
	}
	if abstract.Direct != direct || abstract.OCM != ocm || abstract.Profit != profit {
		t.Errorf("subtotals %s/%s/%s do not sum the rows %s/%s/%s",
			FormatPeso(abstract.Direct), FormatPeso(abstract.OCM), FormatPeso(abstract.Profit),
			FormatPeso(direct), FormatPeso(ocm), FormatPeso(profit))
	}
	// direct + OCM + profit equals the sum of the analysis totals, which the
	// bid total may differ from only by the rounding the tool declares.
	drift := abstract.Total - (direct + ocm + profit)
	var declared Centavos
	for _, row := range abstract.Rows {
		declared += row.Analysis.RoundingDrift
	}
	if drift != declared {
		t.Errorf("the bid total is %s off the build-up but the tool declares %s of rounding",
			FormatPeso(drift), FormatPeso(declared))
	}
}

// AN UNPRICED ITEM MUST NOT READ AS A FINISHED TOTAL. This is the defect class
// the whole catalog is most afraid of: a total that looks like the bid and is
// quietly missing an item.
func TestUnpricedItemMakesTheTotalLoudlyIncomplete(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
		Request{Code: "NOT-IN-LIBRARY", Quantity: 50 * QtyScale, Unit: "cu.m"},
	))

	if abstract.Complete {
		t.Fatal("an abstract with an unpriced item was marked complete")
	}
	if abstract.UnpricedItems != 1 {
		t.Fatalf("unpriced items = %d, want 1", abstract.UnpricedItems)
	}
	if len(abstract.UnpricedCodes) != 1 || abstract.UnpricedCodes[0] != "NOT-IN-LIBRARY" {
		t.Errorf("unpriced codes = %v, want the missing item named", abstract.UnpricedCodes)
	}
	if !abstract.Blocked() {
		t.Error("an abstract missing a pay item's cost is not blocked")
	}
	flag, found := findFlag(abstract.Flags, FlagNoData)
	if !found {
		t.Fatalf("no missing-data flag: %v", abstract.Flags)
	}
	if !strings.Contains(flag.Message, "UNDERCOUNT") {
		t.Errorf("the flag does not say the total is an undercount: %s", flag.Message)
	}
	// And the unpriced row contributes nothing rather than a zero price being
	// printed as if it were the item's cost.
	for _, row := range abstract.Rows {
		if row.Code == "NOT-IN-LIBRARY" && row.Priced {
			t.Error("the unfound item was marked priced")
		}
	}
	// The one priced row is the whole of the total.
	if abstract.Total != abstract.Rows[0].Extended {
		t.Errorf("total = %s, want just the one priced row at %s",
			FormatPeso(abstract.Total), FormatPeso(abstract.Rows[0].Extended))
	}
}

// An empty bill of quantities totals nought because it is empty, and says so.
func TestEmptyEstimateSaysWhyItIsZero(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate())
	if abstract.Total != 0 {
		t.Errorf("total = %s on an empty bill", FormatPeso(abstract.Total))
	}
	if abstract.Complete {
		t.Error("an empty bill was marked complete")
	}
	flag, found := findFlag(abstract.Flags, FlagNoData)
	if !found || !strings.Contains(flag.Message, "not because the work is free") {
		t.Errorf("an empty bill does not explain its nought total: %v", abstract.Flags)
	}
}

// An over-ceiling markup blocks the whole abstract, not just the rows.
func TestOverCeilingBlocksTheAbstract(t *testing.T) {
	estimate := testEstimate(Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"})
	estimate.Markups.OCMBp = 2000 // over the 15% bracket ceiling
	abstract := Build(testLibrary(), testCeilings(), estimate)

	if !abstract.Blocked() {
		t.Fatal("an abstract whose markup exceeds the configured ceiling is not blocked")
	}
	if _, found := findFlag(abstract.Flags, FlagOverCeiling); !found {
		t.Fatalf("no over-ceiling flag: %v", abstract.Flags)
	}
	if abstract.OCMBp != 2000 {
		t.Error("the abstract silently changed the markup the estimator typed")
	}
}

// With no ceiling table at all, the tool says nothing was checked — never that
// nothing was exceeded.
func TestNoCeilingTableIsReportedNotPassed(t *testing.T) {
	abstract := Build(testLibrary(), &Ceilings{},
		testEstimate(Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"}))

	if abstract.Ceiling.Configured {
		t.Fatal("an empty ceiling table reported a configured ceiling")
	}
	if abstract.Ceiling.Exceeded() {
		t.Fatal("an empty ceiling table reported an exceeded ceiling")
	}
	flag, found := findFlag(abstract.Flags, FlagNoCeiling)
	if !found {
		t.Fatalf("no ceiling flag at all: %v", abstract.Flags)
	}
	for _, phrase := range []string{"not checked", "nothing was cleared"} {
		if !strings.Contains(strings.ToLower(flag.Message), phrase) {
			t.Errorf("the message could be read as a pass: %s", flag.Message)
		}
	}
	// The items still price: a missing ceiling table is a warning on the
	// estimate, not a reason to refuse to do the arithmetic.
	if !abstract.Rows[0].Priced {
		t.Error("an item went unpriced only because no ceiling table was configured")
	}
	if !abstract.Draft {
		t.Error("an unchecked ceiling leaves the estimate submittable")
	}
}

// Unverified constants keep the estimate in DRAFT even when every figure adds
// up: the arithmetic being right says nothing about the constants being right.
func TestUnverifiedConstantsKeepTheEstimateInDraft(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(),
		testEstimate(Request{Code: "TEST-UNVER", Quantity: 100 * QtyScale, Unit: "cu.m"}))
	if !abstract.Rows[0].Priced {
		t.Fatalf("an unverified item was not priced: %v", abstract.Rows[0].Analysis.Flags)
	}
	if !abstract.Draft {
		t.Fatal("an estimate built on unverified constants is not a draft")
	}
	if _, found := findFlag(abstract.Flags, FlagUnverified); !found {
		t.Errorf("the unverified constants were not reported on the abstract: %v", abstract.Flags)
	}
}

func TestEstimateItemEditing(t *testing.T) {
	estimate := testEstimate()
	if _, err := estimate.PutItem(Request{Code: "TEST-01", Quantity: 10 * QtyScale, Unit: "cu.m"}); err != nil {
		t.Fatal(err)
	}
	if _, err := estimate.PutItem(Request{Code: "test-01", Quantity: 20 * QtyScale, Unit: "cu.m"}); err != nil {
		t.Fatal(err)
	}
	if len(estimate.Items) != 1 {
		t.Errorf("a differently cased code added a second row: %d rows", len(estimate.Items))
	}
	if estimate.Items[0].Quantity != 20*QtyScale {
		t.Errorf("the quantity was not replaced: %s", estimate.Items[0].Quantity)
	}
	if _, err := estimate.PutItem(Request{Code: "  ", Quantity: 1}); err == nil {
		t.Error("a bill line with no pay item number was accepted")
	}
	if !estimate.RemoveItem("TEST-01") {
		t.Error("the row was not removed")
	}
	if estimate.RemoveItem("TEST-01") {
		t.Error("removing a row that is not there reported success")
	}
}

// The readiness answer always carries the form notice, because the form is
// never something this tool can clear.
func TestReadinessAlwaysNamesTheFormProblem(t *testing.T) {
	desk := &Desk{Library: *testLibrary(), Ceilings: *testCeilings(),
		Estimate: testEstimate(Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"})}
	ready := desk.Ready()
	if ready.Draft {
		t.Errorf("a complete, verified, in-ceiling estimate is still a draft: %v", ready.Reasons)
	}
	if !strings.Contains(ready.Reminder, "NOT the DPWH prescribed") {
		t.Errorf("the readiness answer does not carry the form notice: %q", ready.Reminder)
	}

	empty := New()
	emptyReady := empty.Ready()
	if !emptyReady.Blocked {
		t.Error("a desk with an empty pay-item library is not blocked")
	}
}
