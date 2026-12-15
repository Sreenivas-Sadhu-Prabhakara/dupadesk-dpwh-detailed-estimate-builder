package dupa

import (
	"encoding/csv"
	"strings"
	"testing"
)

// Every sheet the tool produces must carry the notice that the LAYOUT is the
// tool's own and not the prescribed form. Three tools in this catalog have
// already shipped the opposite defect.
func TestEverySheetCarriesTheLayoutNotice(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
	))

	var text strings.Builder
	if err := WriteAbstractText(&text, abstract); err != nil {
		t.Fatal(err)
	}
	var sheet strings.Builder
	if err := WriteDUPA(&sheet, abstract.Rows[0].Analysis, abstract.LibraryEdition); err != nil {
		t.Fatal(err)
	}
	var book strings.Builder
	if err := WriteAbstractCSV(&book, abstract); err != nil {
		t.Fatal(err)
	}

	// Compared with the line breaks collapsed: the sheets wrap long notices to
	// the page width, and where a line happens to break is not the point.
	for name, out := range map[string]string{
		"abstract (text)": flat(text.String()),
		"DUPA sheet":      flat(sheet.String()),
		"abstract (CSV)":  flat(book.String()),
	} {
		if !strings.Contains(out, "NOT the DPWH prescribed DUPA form") {
			t.Errorf("the %s does not say the layout is this tool's own", name)
		}
		if !strings.Contains(out, "RA 9184") {
			t.Errorf("the %s does not point at the bidding documents", name)
		}
		if !strings.Contains(out, "rounds half away from zero") {
			t.Errorf("the %s does not state the rounding basis", name)
		}
		if strings.Contains(strings.ToLower(out), "ready for submission") {
			t.Errorf("the %s claims to be ready for submission; the arithmetic may be, the FORM is not this tool's to clear", name)
		}
	}
}

// The DUPA sheet shows the whole chain, so an estimator can answer a committee
// from the paper in front of them.
func TestDUPASheetShowsTheWholeChain(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(1000, 800), 400_000_00,
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"})
	var sheet strings.Builder
	if err := WriteDUPA(&sheet, analysis, "TEST FIXTURE"); err != nil {
		t.Fatal(err)
	}
	out := flat(sheet.String())
	for _, want := range []string{
		"DIRECT COST", "57,000.00", // the direct cost
		"OCM at 10% of PHP 57,000.00", "5,700.00",
		"Profit at 8% of PHP 57,000.00", "4,560.00",
		"TOTAL COST", "67,260.00",
		"UNIT PRICE", "672.60",
		"EXTENDED",
		"Constants from", "Edition", "Verified",
		"LABOUR", "EQUIPMENT", "MATERIALS",
		"= 20 hr x PHP 100.00/hr",  // the labour derivation
		"200 bag x PHP 250.00/bag", // the material derivation
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the DUPA sheet does not show %q", want)
		}
	}
}

// An unpriced item prints a dash and an explanation, never a figure.
func TestUnpricedSheetPrintsNoPrice(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(1000, 800), 400_000_00,
		Request{Code: "NOT-IN-LIBRARY", Quantity: 100 * QtyScale, Unit: "cu.m"})
	var sheet strings.Builder
	if err := WriteDUPA(&sheet, analysis, "TEST FIXTURE"); err != nil {
		t.Fatal(err)
	}
	out := sheet.String()
	if !strings.Contains(out, "NO UNIT PRICE") {
		t.Error("an unpriced sheet does not say so")
	}
	if !strings.Contains(out, DraftStamp) {
		t.Error("an unpriced sheet is not stamped draft")
	}
	if strings.Contains(out, "UNIT PRICE  =") {
		t.Error("an unpriced sheet printed a unit price line anyway")
	}
	if !strings.Contains(out, "PHP 0.00") {
		t.Error("the sheet should explain why it is NOT showing PHP 0.00")
	}
}

// The abstract sheet reconciles on its face: the total, re-added, and said to
// reconcile.
func TestAbstractSheetShowsItsOwnReconciliation(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
		Request{Code: "TEST-MAT", Quantity: 250 * QtyScale, Unit: "sq.m"},
	))
	var text strings.Builder
	if err := WriteAbstractText(&text, abstract); err != nil {
		t.Fatal(err)
	}
	out := text.String()
	if !strings.Contains(out, "It reconciles.") {
		t.Error("the abstract does not state that it reconciles")
	}
	if !strings.Contains(out, FormatPeso(abstract.Total)) {
		t.Errorf("the abstract does not print its own total %s", FormatPeso(abstract.Total))
	}
	// And the per-item DUPAs ride underneath it.
	if strings.Count(out, "DETAILED UNIT PRICE ANALYSIS (DUPA)") != 2 {
		t.Error("the abstract does not carry a DUPA for each of its two items")
	}
}

// An incomplete total must say INCOMPLETE where the total is printed, not only
// in a findings block somebody may not read.
func TestIncompleteTotalIsMarkedAtTheTotal(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
		Request{Code: "NOT-IN-LIBRARY", Quantity: 50 * QtyScale, Unit: "cu.m"},
	))
	var text strings.Builder
	if err := WriteAbstractText(&text, abstract); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "TOTAL (INCOMPLETE") {
		t.Error("the printed total does not say it is incomplete")
	}
	var book strings.Builder
	if err := WriteAbstractCSV(&book, abstract); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(book.String(), "TOTAL IS INCOMPLETE") {
		t.Error("the spreadsheet does not warn at the top that the total is incomplete")
	}
	if !strings.Contains(book.String(), "TOTAL (INCOMPLETE") {
		t.Error("the spreadsheet's total row does not say it is incomplete")
	}
}

// The CSV must parse, and its item rows must carry the figures a reader would
// retype onto a form.
func TestAbstractCSVParsesAndCarriesTheFigures(t *testing.T) {
	abstract := Build(testLibrary(), testCeilings(), testEstimate(
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
	))
	var book strings.Builder
	if err := WriteAbstractCSV(&book, abstract); err != nil {
		t.Fatal(err)
	}
	reader := csv.NewReader(strings.NewReader(book.String()))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("the spreadsheet does not parse: %v", err)
	}
	var itemRow []string
	for _, record := range records {
		if len(record) > 5 && record[0] == "TEST-01" {
			itemRow = record
		}
	}
	if itemRow == nil {
		t.Fatal("no row for TEST-01 in the spreadsheet")
	}
	if itemRow[4] != "672.60" || itemRow[5] != "67,260.00" {
		t.Errorf("the item row carries unit price %q and amount %q", itemRow[4], itemRow[5])
	}
	if itemRow[14] != "yes" {
		t.Errorf("the verified column reads %q", itemRow[14])
	}
}

// An unverified or over-ceiling estimate is stamped DRAFT on the sheet itself,
// so a printout cannot be mistaken for a finished document.
func TestDraftStampOnTheSheet(t *testing.T) {
	estimate := testEstimate(Request{Code: "TEST-UNVER", Quantity: 100 * QtyScale, Unit: "cu.m"})
	abstract := Build(testLibrary(), testCeilings(), estimate)
	var text strings.Builder
	if err := WriteAbstractText(&text, abstract); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), DraftStamp) {
		t.Error("an abstract built on unverified constants is not stamped draft")
	}
}

// flat collapses every run of whitespace to one space, so a test can assert
// what a sheet says without asserting where it wrapped.
func flat(text string) string { return strings.Join(strings.Fields(text), " ") }

func TestWrapKeepsLinesInsideTheWidth(t *testing.T) {
	text := wrap(LayoutNotice, 60, "")
	for _, line := range strings.Split(text, "\n") {
		if len([]rune(line)) > 60 {
			t.Errorf("a wrapped line is %d characters: %q", len([]rune(line)), line)
		}
	}
	if wrap("", 10, "") != "" {
		t.Error("wrapping nothing produced something")
	}
}

func TestTrunc(t *testing.T) {
	for _, c := range []struct {
		in    string
		width int
		want  string
	}{
		{"short", 10, "short"},
		{"exactly-10", 10, "exactly-10"},
		{"far too long for this", 10, "far too l…"},
	} {
		if got := trunc(c.in, c.width); got != c.want {
			t.Errorf("trunc(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
	}
}
