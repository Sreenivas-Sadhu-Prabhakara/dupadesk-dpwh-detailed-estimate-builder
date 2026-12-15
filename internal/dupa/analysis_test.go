package dupa

import (
	"strings"
	"testing"
)

// Every pay item in these tests carries constants that are MADE UP for the
// test. They are not DPWH Blue Book values, they are not taken from any
// published reference, and they are deliberately round so that the expected
// figures below can be worked out by hand on paper. What is being tested is the
// arithmetic chain, which is the whole of what this tool ships.

func testLibrary() *Library {
	return &Library{
		Edition: "TEST FIXTURE — invented constants, not Blue Book data",
		Items: []PayItem{
			{
				// 100 cu.m at 10 cu.m/hr = 10 hr.
				//   labour    2 x 10 hr x 100.00 = 2,000.00
				//   equipment 1 x 10 hr x 500.00 = 5,000.00
				//   material  2 bags/cu.m x 100 = 200 bags x 250.00 = 50,000.00
				//   direct = 57,000.00
				Code: "TEST-01", Name: "Invented item, hand-checkable", Unit: "cu.m",
				OutputPerHour: 10 * QtyScale,
				Resources: []Resource{
					{Kind: Labour, Name: "Labourer", Unit: "hr", Count: 2 * QtyScale, Rate: 10000},
					{Kind: Equipment, Name: "Machine", Unit: "hr", Count: 1 * QtyScale, Rate: 50000},
					{Kind: Material, Name: "Bagged material", Unit: "bag", Count: 2 * QtyScale, Rate: 25000},
				},
				Source: "test fixture", Edition: "none", Verified: true,
			},
			{
				// Materials only: no hourly resources, so no output needed.
				Code: "TEST-MAT", Name: "Material only", Unit: "sq.m",
				Resources: []Resource{
					{Kind: Material, Name: "Sheet", Unit: "pc", Count: 1 * QtyScale, Rate: 12500},
				},
				Source: "test fixture", Edition: "none", Verified: true,
			},
			{
				// An hourly rate with no output per hour: the classic half-loaded
				// item. There is nothing to divide the rate by.
				Code: "TEST-NOOUT", Name: "Equipment with no output per hour", Unit: "cu.m",
				OutputPerHour: 0,
				Resources: []Resource{
					{Kind: Equipment, Name: "Backhoe", Unit: "hr", Count: 1 * QtyScale, Rate: 150000},
				},
				Source: "test fixture", Edition: "none", Verified: true,
			},
			{
				// In the library with its code, name and unit, but nobody has
				// typed the constants in yet.
				Code: "TEST-EMPTY", Name: "Recorded but not yet loaded", Unit: "l.m",
				Resources: []Resource{},
				Source:    "test fixture", Edition: "none", Verified: true,
			},
			{
				// Loaded but never checked against its source.
				Code: "TEST-UNVER", Name: "Loaded, not verified", Unit: "cu.m",
				OutputPerHour: 10 * QtyScale,
				Resources: []Resource{
					{Kind: Labour, Name: "Labourer", Unit: "hr", Count: 1 * QtyScale, Rate: 10000},
				},
				Source: "somebody's photocopy", Edition: "unknown", Verified: false,
			},
		},
	}
}

func testCeilings() *Ceilings {
	// Invented brackets, so the ceiling logic can be tested. A real estimator
	// types in the ones from the issuance current for their bid.
	return &Ceilings{Brackets: []CeilingBracket{
		{UpTo: 500_000_00, OCMBp: 1500, ProfitBp: 1000, Source: "test fixture"},
		{UpTo: 0, OCMBp: 800, ProfitBp: 800, Source: "test fixture"},
	}}
}

func markupsOnDirect(ocm, profit int) Markups {
	return Markups{Base: OnDirect, OCMBp: ocm, ProfitBp: profit}
}

// The whole chain, on figures a person can check on paper.
//
//	direct     = 2,000 + 5,000 + 50,000   = 57,000.00
//	OCM 10%    of 57,000                  =  5,700.00
//	profit 8%  of 57,000                  =  4,560.00
//	total                                 = 67,260.00  for 100 cu.m
//	unit price = 67,260.00 / 100           =    672.60
//	extended   = 672.60 x 100              = 67,260.00
func TestAnalyseWholeChain(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(1000, 800), 400_000_00,
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"})

	if !analysis.Priced {
		t.Fatalf("the item was not priced: %v", analysis.Flags)
	}
	for _, c := range []struct {
		name string
		got  Centavos
		want Centavos
	}{
		{"labour", analysis.Labour, 200000},
		{"equipment", analysis.Equipment, 500000},
		{"materials", analysis.Materials, 5000000},
		{"direct", analysis.Direct, 5700000},
		{"OCM", analysis.OCM, 570000},
		{"profit", analysis.Profit, 456000},
		{"total", analysis.Total, 6726000},
		{"unit price", analysis.UnitPrice, 67260},
		{"extended", analysis.Extended, 6726000},
	} {
		if c.got != c.want {
			t.Errorf("%s = %s, want %s", c.name, FormatPeso(c.got), FormatPeso(c.want))
		}
	}
	if analysis.CrewHours != 10*QtyScale {
		t.Errorf("crew hours = %s, want 10", analysis.CrewHours)
	}
	if analysis.RoundingDrift != 0 {
		t.Errorf("rounding drift = %s on figures that divide exactly", FormatPeso(analysis.RoundingDrift))
	}
}

// Every unit price must reproduce from its own breakdown. This is the property
// an estimator is standing on when a committee asks where a figure came from:
// the lines on the sheet add up to the subtotals, the subtotals add up to the
// direct cost, and the direct cost plus the markups divided by the quantity is
// the unit price printed on the bid form.
func TestUnitPriceReproducesFromItsBreakdown(t *testing.T) {
	library, ceilings := testLibrary(), testCeilings()
	cases := []struct {
		name    string
		code    string
		unit    string
		qty     Qty
		markups Markups
	}{
		{"round quantity", "TEST-01", "cu.m", 100 * QtyScale, markupsOnDirect(1000, 800)},
		{"awkward quantity", "TEST-01", "cu.m", 137500, markupsOnDirect(1237, 843)},
		{"a single unit", "TEST-01", "cu.m", 1 * QtyScale, markupsOnDirect(1000, 800)},
		{"a fraction of a unit", "TEST-01", "cu.m", 500, markupsOnDirect(1000, 800)},
		{"materials only", "TEST-MAT", "sq.m", 33333, markupsOnDirect(999, 101)},
		{"profit on direct plus OCM", "TEST-01", "cu.m", 137500,
			Markups{Base: OnDirectPlusOCM, OCMBp: 1237, ProfitBp: 843}},
		{"no markups at all", "TEST-01", "cu.m", 7 * QtyScale, markupsOnDirect(0, 0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			analysis := Analyse(library, ceilings, c.markups, 400_000_00,
				Request{Code: c.code, Quantity: c.qty, Unit: c.unit})
			if !analysis.Priced {
				t.Fatalf("not priced: %v", analysis.Flags)
			}

			// 1. the lines add up to their subtotals
			for _, group := range analysis.Groups {
				var sum Centavos
				for _, line := range group.Lines {
					sum += line.Amount
				}
				if sum != group.Subtotal {
					t.Errorf("%s lines sum to %s but the subtotal says %s",
						group.Label, FormatPeso(sum), FormatPeso(group.Subtotal))
				}
			}

			// 2. the subtotals add up to the direct cost
			if analysis.Labour+analysis.Equipment+analysis.Materials != analysis.Direct {
				t.Errorf("labour + equipment + materials = %s but direct cost says %s",
					FormatPeso(analysis.Labour+analysis.Equipment+analysis.Materials), FormatPeso(analysis.Direct))
			}

			// 3. the markups come off the base the sheet says they do
			wantOCM, err := Pct(analysis.OCMBase, analysis.OCMBp)
			if err != nil {
				t.Fatal(err)
			}
			if wantOCM != analysis.OCM {
				t.Errorf("OCM %s of %s is %s, sheet says %s", FormatBp(analysis.OCMBp),
					FormatPeso(analysis.OCMBase), FormatPeso(wantOCM), FormatPeso(analysis.OCM))
			}
			wantProfit, err := Pct(analysis.ProfitBase, analysis.ProfitBp)
			if err != nil {
				t.Fatal(err)
			}
			if wantProfit != analysis.Profit {
				t.Errorf("profit %s of %s is %s, sheet says %s", FormatBp(analysis.ProfitBp),
					FormatPeso(analysis.ProfitBase), FormatPeso(wantProfit), FormatPeso(analysis.Profit))
			}

			// 4. direct + OCM + profit is the total
			if analysis.Direct+analysis.OCM+analysis.Profit != analysis.Total {
				t.Errorf("direct + OCM + profit = %s but the total says %s",
					FormatPeso(analysis.Direct+analysis.OCM+analysis.Profit), FormatPeso(analysis.Total))
			}

			// 5. the total over the quantity is the unit price on the form
			wantUnit, err := DivQty(analysis.Total, c.qty)
			if err != nil {
				t.Fatal(err)
			}
			if wantUnit != analysis.UnitPrice {
				t.Errorf("%s / %s = %s, sheet says %s", FormatPeso(analysis.Total), c.qty,
					FormatPeso(wantUnit), FormatPeso(analysis.UnitPrice))
			}

			// 6. and the committee's own check: unit price x quantity
			wantExtended, err := MulQty(analysis.UnitPrice, c.qty)
			if err != nil {
				t.Fatal(err)
			}
			if wantExtended != analysis.Extended {
				t.Errorf("%s x %s = %s, sheet says %s", FormatPeso(analysis.UnitPrice), c.qty,
					FormatPeso(wantExtended), FormatPeso(analysis.Extended))
			}
			if analysis.Extended-analysis.Total != analysis.RoundingDrift {
				t.Errorf("rounding drift is not extended minus total")
			}
		})
	}
}

// The two markup bases give different totals, and the tool must not quietly
// pick one. On a direct cost of 57,000 with OCM 10% and profit 8%:
//
//	on the direct cost       : 5,700 + 4,560             = 67,260
//	on direct plus OCM       : 5,700 + 8% of 62,700      = 67,716
func TestMarkupBasesDiffer(t *testing.T) {
	library, ceilings := testLibrary(), testCeilings()
	request := Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"}

	onDirect := Analyse(library, ceilings, Markups{Base: OnDirect, OCMBp: 1000, ProfitBp: 800}, 400_000_00, request)
	onPlus := Analyse(library, ceilings, Markups{Base: OnDirectPlusOCM, OCMBp: 1000, ProfitBp: 800}, 400_000_00, request)

	if onDirect.Total != 6726000 {
		t.Errorf("on the direct cost: total = %s, want 67,260.00", FormatPeso(onDirect.Total))
	}
	if onPlus.Total != 6771600 {
		t.Errorf("on direct plus OCM: total = %s, want 67,716.00", FormatPeso(onPlus.Total))
	}
	if onPlus.ProfitBase != onDirect.Direct+onDirect.OCM {
		t.Errorf("the profit base on the second convention should be direct + OCM")
	}
	if onDirect.Total == onPlus.Total {
		t.Error("the two markup bases produced the same total; the whole reason the setting exists is that they do not")
	}
}

// The failure cases. Each one must surface loudly and none may produce a price.
func TestAnalyseFaults(t *testing.T) {
	library, ceilings := testLibrary(), testCeilings()
	cases := []struct {
		name      string
		request   Request
		markups   Markups
		contract  Centavos
		wantFlag  string
		wantBlock bool
		wantText  string
	}{
		{
			name:      "a pay item with nothing loaded for it",
			request:   Request{Code: "NOT-IN-LIBRARY", Quantity: 100 * QtyScale, Unit: "cu.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagNoData,
			wantBlock: true,
			wantText:  "no Blue Book data",
		},
		{
			name:      "a pay item recorded but with no constants yet",
			request:   Request{Code: "TEST-EMPTY", Quantity: 100 * QtyScale, Unit: "l.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagNoConstants,
			wantBlock: true,
			wantText:  "no labour, equipment or material constants",
		},
		{
			name:      "a zero quantity",
			request:   Request{Code: "TEST-01", Quantity: 0, Unit: "cu.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagBadQuantity,
			wantBlock: true,
			wantText:  "quantity of 0",
		},
		{
			name:      "a negative quantity",
			request:   Request{Code: "TEST-01", Quantity: -5 * QtyScale, Unit: "cu.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagBadQuantity,
			wantBlock: true,
			wantText:  "nought or less",
		},
		{
			name:      "equipment with an hourly rate and no output per hour",
			request:   Request{Code: "TEST-NOOUT", Quantity: 100 * QtyScale, Unit: "cu.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagNoOutput,
			wantBlock: true,
			wantText:  "no output per hour",
		},
		{
			name:      "a markup above the ceiling the operator configured",
			request:   Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
			markups:   markupsOnDirect(2000, 800), // 20% against a 15% bracket ceiling
			contract:  400_000_00,
			wantFlag:  FlagOverCeiling,
			wantBlock: true,
			wantText:  "has NOT reduced your figure",
		},
		{
			name:      "a bill unit that is not the pay item's unit",
			request:   Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "sq.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagUnitMismatch,
			wantBlock: true,
			wantText:  "will not reconcile them for you",
		},
		{
			name:      "no markup basis set",
			request:   Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
			markups:   Markups{OCMBp: 1000, ProfitBp: 800},
			contract:  400_000_00,
			wantFlag:  FlagNoMarkupBase,
			wantBlock: true,
			wantText:  "does not say what OCM and profit are taken of",
		},
		{
			name:      "no contract amount, so no ceiling could be chosen",
			request:   Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  0,
			wantFlag:  FlagNoCeiling,
			wantBlock: false,
			wantText:  "NOT a finding that your markups are within the cap",
		},
		{
			name:      "constants nobody has verified",
			request:   Request{Code: "TEST-UNVER", Quantity: 100 * QtyScale, Unit: "cu.m"},
			markups:   markupsOnDirect(1000, 800),
			contract:  400_000_00,
			wantFlag:  FlagUnverified,
			wantBlock: false,
			wantText:  "stamped DRAFT",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			analysis := Analyse(library, ceilings, c.markups, c.contract, c.request)
			flag, found := findFlag(analysis.Flags, c.wantFlag)
			if !found {
				t.Fatalf("no %s flag; flags were %v", c.wantFlag, analysis.Flags)
			}
			if !strings.Contains(flag.Message, c.wantText) {
				t.Errorf("the %s message does not say %q: %s", c.wantFlag, c.wantText, flag.Message)
			}
			if c.wantBlock {
				if flag.Severity != Blocking {
					t.Errorf("%s is a %s; it must be blocking", c.wantFlag, flag.Severity)
				}
				if analysis.Priced {
					t.Errorf("the item was priced at %s anyway; a blocking fault must leave no price at all", FormatPeso(analysis.UnitPrice))
				}
				if analysis.UnitPrice != 0 || analysis.Extended != 0 {
					t.Errorf("an unpriced item carries a unit price of %s; it must be left at nought AND marked unpriced so no sheet prints it as a figure", FormatPeso(analysis.UnitPrice))
				}
			} else if !analysis.Priced {
				t.Errorf("a %s warning stopped the price; it should only warn: %v", c.wantFlag, analysis.Flags)
			}
			if !analysis.Draft() {
				t.Error("an analysis with a flag on it is not a draft")
			}
		})
	}
}

// A markup over the ceiling must be reported as over, not quietly reduced to
// the cap. A figure the estimator did not type is a figure they cannot defend.
func TestOverCeilingIsNeverClamped(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(2000, 800), 400_000_00,
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"})
	if analysis.OCMBp != 2000 {
		t.Errorf("the recorded OCM became %s; the tool must keep what the estimator typed", FormatBp(analysis.OCMBp))
	}
	if analysis.Priced {
		t.Error("an over-ceiling estimate was priced; it must be blocked so the figure cannot be submitted by accident")
	}
}

// The item that is only material has no crew, so it needs no output per hour
// and must price cleanly. 33.333 sq.m x 1 pc x 125.00 = 4,166.625 -> 4,166.63.
func TestMaterialOnlyItemNeedsNoOutput(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(0, 0), 400_000_00,
		Request{Code: "TEST-MAT", Quantity: 33333, Unit: "sq.m"})
	if !analysis.Priced {
		t.Fatalf("a material-only item was not priced: %v", analysis.Flags)
	}
	if analysis.Materials != 416663 {
		t.Errorf("materials = %s, want 4,166.63", FormatPeso(analysis.Materials))
	}
	if analysis.CrewHours != 0 {
		t.Errorf("a material-only item reported %s crew hours", analysis.CrewHours)
	}
}

// A bill line with no unit stated takes the pay item's own unit rather than
// being refused: an estimator who leaves the column blank has not asserted a
// conflicting unit.
func TestEmptyBillUnitTakesThePayItemUnit(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(1000, 800), 400_000_00,
		Request{Code: "TEST-01", Quantity: 100 * QtyScale})
	if _, found := findFlag(analysis.Flags, FlagUnitMismatch); found {
		t.Error("a blank bill unit was treated as a mismatch")
	}
	if analysis.Unit != "cu.m" {
		t.Errorf("unit = %q, want the pay item's own cu.m", analysis.Unit)
	}
}

// Every priced line carries the arithmetic that produced it, in words.
func TestEveryLineShowsItsDerivation(t *testing.T) {
	analysis := Analyse(testLibrary(), testCeilings(), markupsOnDirect(1000, 800), 400_000_00,
		Request{Code: "TEST-01", Quantity: 100 * QtyScale, Unit: "cu.m"})
	if len(analysis.Groups) != 3 {
		t.Fatalf("got %d cost groups, want labour, equipment and materials", len(analysis.Groups))
	}
	for _, group := range analysis.Groups {
		for _, line := range group.Lines {
			if strings.TrimSpace(line.Derivation) == "" {
				t.Errorf("%s / %s carries no derivation", group.Label, line.Name)
			}
			if !strings.Contains(line.Derivation, FormatPeso(line.Amount)) {
				t.Errorf("%s derivation does not end in its own amount %s: %s",
					line.Name, FormatPeso(line.Amount), line.Derivation)
			}
		}
	}
}

// Rounding the unit price to the centavo can move the extended amount off the
// analysis total. The tool must show that difference rather than hide it.
//
//	3 ea x 333.34   = 1,000.02 direct
//	+ OCM 10%        =   100.00  (100.002 rounded to the centavo)
//	total            = 1,100.02
//	unit price       = 1,100.02 / 3 = 366.673... -> 366.67
//	extended         = 366.67 x 3   = 1,100.01   -> one centavo short of the total
func TestRoundingDriftIsReported(t *testing.T) {
	library := &Library{Edition: "test", Items: []PayItem{{
		Code: "DRIFT", Name: "Drift", Unit: "ea",
		Resources: []Resource{{Kind: Material, Name: "Thing", Unit: "ea", Count: QtyScale, Rate: 33334}},
		Source:    "test fixture", Edition: "none", Verified: true,
	}}}
	analysis := Analyse(library, testCeilings(), markupsOnDirect(1000, 0), 400_000_00,
		Request{Code: "DRIFT", Quantity: 3 * QtyScale, Unit: "ea"})
	if !analysis.Priced {
		t.Fatalf("not priced: %v", analysis.Flags)
	}
	if analysis.Total != 110002 {
		t.Fatalf("total = %s, want 1,100.02", FormatPeso(analysis.Total))
	}
	if analysis.UnitPrice != 36667 {
		t.Errorf("unit price = %s, want 366.67", FormatPeso(analysis.UnitPrice))
	}
	if analysis.Extended != 110001 {
		t.Errorf("extended = %s, want 1,100.01", FormatPeso(analysis.Extended))
	}
	if analysis.RoundingDrift != -1 {
		t.Fatalf("rounding drift = %s, want -0.01", FormatPeso(analysis.RoundingDrift))
	}
	flag, found := findFlag(analysis.Flags, FlagRoundingDrift)
	if !found {
		t.Fatalf("the rounding difference was not reported: %v", analysis.Flags)
	}
	if !strings.Contains(flag.Message, "-0.01") {
		t.Errorf("the rounding message does not name the difference: %s", flag.Message)
	}
	// The bid form carries the rounded figure, which is what a committee can
	// multiply out. That is the stated basis and it must hold.
	if back, _ := MulQty(analysis.UnitPrice, 3*QtyScale); back != analysis.Extended {
		t.Errorf("unit price x quantity = %s but the form shows %s", FormatPeso(back), FormatPeso(analysis.Extended))
	}
}

func findFlag(flags []Flag, code string) (Flag, bool) {
	for _, flag := range flags {
		if flag.Code == code {
			return flag, true
		}
	}
	return Flag{}, false
}
