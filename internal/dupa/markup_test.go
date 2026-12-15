package dupa

import (
	"strings"
	"testing"
)

// The brackets below are INVENTED for the test. The tool ships no ceiling
// figures: OCM and profit ceilings in Philippine public works are set by
// departmental issuance, vary by contract amount and are revised, and this tool
// could source none of them. What is tested is the bracket arithmetic.
func bracketTable() *Ceilings {
	ceilings := &Ceilings{}
	for _, bracket := range []CeilingBracket{
		{UpTo: 0, OCMBp: 500, ProfitBp: 500, Source: "test fixture"},
		{UpTo: 100_000_00, OCMBp: 1500, ProfitBp: 1000, Source: "test fixture"},
		{UpTo: 1_000_000_00, OCMBp: 1200, ProfitBp: 1000, Source: "test fixture"},
	} {
		if err := ceilings.Put(bracket); err != nil {
			panic(err)
		}
	}
	return ceilings
}

// The table sorts low to high with the open bracket last, however it was
// entered, so the lookup can walk it in order.
func TestBracketsSortWithTheOpenBracketLast(t *testing.T) {
	ceilings := bracketTable()
	if len(ceilings.Brackets) != 3 {
		t.Fatalf("%d brackets", len(ceilings.Brackets))
	}
	if ceilings.Brackets[0].UpTo != 100_000_00 || ceilings.Brackets[1].UpTo != 1_000_000_00 {
		t.Errorf("brackets out of order: %v", ceilings.Brackets)
	}
	if ceilings.Brackets[2].UpTo != 0 {
		t.Error("the open bracket is not last")
	}
}

func TestBracketLookup(t *testing.T) {
	ceilings := bracketTable()
	cases := []struct {
		name     string
		amount   Centavos
		wantOCM  int
		wantFind bool
	}{
		{"below the first bound", 50_000_00, 1500, true},
		{"exactly the first bound", 100_000_00, 1500, true},
		{"a centavo over it", 100_000_01, 1200, true},
		{"exactly the second bound", 1_000_000_00, 1200, true},
		{"above every bound, into the open bracket", 5_000_000_00, 500, true},
		{"a negative amount", -1, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bracket, found := ceilings.Bracket(c.amount)
			if found != c.wantFind {
				t.Fatalf("found = %v, want %v", found, c.wantFind)
			}
			if found && bracket.OCMBp != c.wantOCM {
				t.Errorf("OCM ceiling = %s, want %s", FormatBp(bracket.OCMBp), FormatBp(c.wantOCM))
			}
		})
	}
}

// With no open top bracket, an amount above the highest bound finds nothing —
// and that must be reported, never read as "within the ceiling".
func TestAmountAboveEveryBracketWithNoOpenBracketIsReported(t *testing.T) {
	ceilings := &Ceilings{}
	if err := ceilings.Put(CeilingBracket{UpTo: 100_000_00, OCMBp: 1500, ProfitBp: 1000, Source: "test fixture"}); err != nil {
		t.Fatal(err)
	}
	check := ceilings.CheckCeilings(5_000_000_00, 1000, 800)
	if check.Configured {
		t.Fatal("a bracket was found above the top of the table")
	}
	if check.Exceeded() {
		t.Fatal("an unfound bracket reported an exceeded ceiling")
	}
	if !strings.Contains(check.Reason, "no bracket in your table covers") {
		t.Errorf("the reason does not name the gap: %q", check.Reason)
	}
}

// The ceiling check flags, and never silently clamps or silently accepts.
func TestCheckCeilings(t *testing.T) {
	ceilings := bracketTable()
	cases := []struct {
		name                  string
		amount                Centavos
		ocm, profit           int
		wantConfigured        bool
		wantOCMOver, wantProf bool
		reasonSays            string
	}{
		{name: "within both", amount: 50_000_00, ocm: 1000, profit: 800, wantConfigured: true},
		{name: "exactly at both ceilings", amount: 50_000_00, ocm: 1500, profit: 1000, wantConfigured: true},
		{name: "OCM over", amount: 50_000_00, ocm: 1501, profit: 800, wantConfigured: true, wantOCMOver: true},
		{name: "profit over", amount: 50_000_00, ocm: 1000, profit: 1001, wantConfigured: true, wantProf: true},
		{name: "both over", amount: 50_000_00, ocm: 9000, profit: 9000, wantConfigured: true, wantOCMOver: true, wantProf: true},
		{name: "no contract amount", amount: 0, ocm: 1000, profit: 800, reasonSays: "no contract amount"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := ceilings.CheckCeilings(c.amount, c.ocm, c.profit)
			if check.Configured != c.wantConfigured {
				t.Fatalf("configured = %v, want %v (%s)", check.Configured, c.wantConfigured, check.Reason)
			}
			if check.OCMOver != c.wantOCMOver || check.ProfitOver != c.wantProf {
				t.Errorf("over = %v/%v, want %v/%v", check.OCMOver, check.ProfitOver, c.wantOCMOver, c.wantProf)
			}
			if check.OCMBp != c.ocm || check.ProfitBp != c.profit {
				t.Error("the check altered the markups it was given; it must only report on them")
			}
			if c.reasonSays != "" && !strings.Contains(check.Reason, c.reasonSays) {
				t.Errorf("reason %q does not say %q", check.Reason, c.reasonSays)
			}
		})
	}
}

// An empty table says the table is empty and says why there is nothing in it,
// so the estimator knows it is theirs to fill rather than a tool fault.
func TestEmptyCeilingTableExplainsItself(t *testing.T) {
	check := (&Ceilings{}).CheckCeilings(50_000_00, 1000, 800)
	if check.Configured || check.Exceeded() {
		t.Fatal("an empty table cleared the markups")
	}
	for _, phrase := range []string{"ceiling table is empty", "ships no OCM or profit ceiling figures"} {
		if !strings.Contains(check.Reason, phrase) {
			t.Errorf("the reason does not say %q: %s", phrase, check.Reason)
		}
	}
}

func TestCeilingBracketNeedsItsSource(t *testing.T) {
	if err := (&Ceilings{}).Put(CeilingBracket{UpTo: 100_000_00, OCMBp: 1500, ProfitBp: 1000}); err == nil {
		t.Error("a ceiling bracket with no issuance behind it was accepted")
	}
	if err := (&Ceilings{}).Put(CeilingBracket{UpTo: 100_000_00, OCMBp: -1, ProfitBp: 1000, Source: "x"}); err == nil {
		t.Error("a negative ceiling was accepted")
	}
}

func TestCeilingPutReplacesAndRemoves(t *testing.T) {
	ceilings := bracketTable()
	if err := ceilings.Put(CeilingBracket{UpTo: 100_000_00, OCMBp: 1600, ProfitBp: 1100, Source: "a newer issuance"}); err != nil {
		t.Fatal(err)
	}
	if len(ceilings.Brackets) != 3 {
		t.Errorf("replacing a bracket added a row: %d", len(ceilings.Brackets))
	}
	bracket, _ := ceilings.Bracket(50_000_00)
	if bracket.OCMBp != 1600 || bracket.Source != "a newer issuance" {
		t.Errorf("the bracket was not replaced: %+v", bracket)
	}
	if !ceilings.Remove(100_000_00) || ceilings.Remove(100_000_00) {
		t.Error("Remove did not report what it did")
	}
}

func TestParseMarkupBase(t *testing.T) {
	for _, raw := range []string{"direct", "DIRECT", " direct-plus-ocm "} {
		if _, err := ParseMarkupBase(raw); err != nil {
			t.Errorf("ParseMarkupBase(%q): %v", raw, err)
		}
	}
	if _, err := ParseMarkupBase("whatever"); err == nil {
		t.Error("an unknown markup basis was accepted")
	}
	if _, err := ParseMarkupBase(""); err == nil {
		t.Error("an empty markup basis was accepted")
	}
}
