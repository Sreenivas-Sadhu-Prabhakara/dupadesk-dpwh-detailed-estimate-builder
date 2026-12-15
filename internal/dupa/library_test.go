package dupa

import (
	"strings"
	"testing"
)

// A pay item cannot be saved without saying where its constants came from. The
// whole point of the library is that the constants are attributable: this tool
// ships none of its own and must never let one in unattributed.
func TestPayItemNeedsItsSourceAndEdition(t *testing.T) {
	good := PayItem{Code: "X-1", Name: "Something", Unit: "cu.m", Source: "my copy", Edition: "2nd"}
	if err := good.Validate(); err != nil {
		t.Fatalf("a properly attributed item was refused: %v", err)
	}

	cases := []struct {
		name string
		item PayItem
		says string
	}{
		{"no source", PayItem{Code: "X-1", Name: "S", Unit: "cu.m", Edition: "2nd"}, "needs a source"},
		{"no edition", PayItem{Code: "X-1", Name: "S", Unit: "cu.m", Source: "my copy"}, "edition"},
		{"no code", PayItem{Name: "S", Unit: "cu.m", Source: "c", Edition: "e"}, "item number"},
		{"no name", PayItem{Code: "X-1", Unit: "cu.m", Source: "c", Edition: "e"}, "description"},
		{"no unit", PayItem{Code: "X-1", Name: "S", Source: "c", Edition: "e"}, "unit of measure"},
		{"negative output", PayItem{Code: "X-1", Name: "S", Unit: "cu.m", Source: "c", Edition: "e", OutputPerHour: -1}, "negative output"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.item.Validate()
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.says) {
				t.Errorf("the refusal does not mention %q: %v", c.says, err)
			}
		})
	}
}

// An item with no constants yet is a legitimate state — it is the state a fresh
// library is in — so it must save, and the analysis must report it rather than
// pricing it.
func TestPayItemWithNoConstantsIsAllowedToExist(t *testing.T) {
	item := PayItem{Code: "X-1", Name: "Not loaded yet", Unit: "cu.m", Source: "my copy", Edition: "2nd"}
	if err := item.Validate(); err != nil {
		t.Fatalf("an item recorded without its constants was refused: %v", err)
	}
	if item.HasConstants() {
		t.Error("an item with no resources reports that it has constants")
	}
	if item.NeedsOutput() {
		t.Error("an item with no hourly resources was said to need an output per hour")
	}
}

func TestResourceValidation(t *testing.T) {
	cases := []struct {
		name     string
		resource Resource
		says     string
	}{
		{"no kind", Resource{Name: "A", Unit: "hr", Count: QtyScale, Rate: 100}, "labour, equipment or material"},
		{"no name", Resource{Kind: Labour, Unit: "hr", Count: QtyScale, Rate: 100}, "needs a name"},
		{"no unit", Resource{Kind: Labour, Name: "A", Count: QtyScale, Rate: 100}, "needs a unit"},
		{"zero count", Resource{Kind: Labour, Name: "A", Unit: "hr", Count: 0, Rate: 100}, "count of 0"},
		{"negative rate", Resource{Kind: Labour, Name: "A", Unit: "hr", Count: QtyScale, Rate: -1}, "negative rate"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.resource.Validate()
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.says) {
				t.Errorf("the refusal does not mention %q: %v", c.says, err)
			}
		})
	}
	// A zero rate is allowed: owner-supplied material at no cost is a real
	// thing, and refusing it would push the estimator into typing a fiction.
	zero := Resource{Kind: Material, Name: "Owner-supplied", Unit: "bag", Count: QtyScale, Rate: 0}
	if err := zero.Validate(); err != nil {
		t.Errorf("a free owner-supplied material was refused: %v", err)
	}
}

// A duplicated resource line within one pay item is a typing slip that would
// double a cost silently.
func TestDuplicateResourceLineIsRefused(t *testing.T) {
	item := PayItem{
		Code: "X-1", Name: "S", Unit: "cu.m", Source: "c", Edition: "e", OutputPerHour: QtyScale,
		Resources: []Resource{
			{Kind: Labour, Name: "Labourer", Unit: "hr", Count: QtyScale, Rate: 100},
			{Kind: Labour, Name: " labourer ", Unit: "hr", Count: QtyScale, Rate: 100},
		},
	}
	if err := item.Validate(); err == nil {
		t.Error("the same labour line twice was accepted; it would double the cost with nothing on the sheet to show it")
	}
}

func TestLibraryPutFindRemove(t *testing.T) {
	library := &Library{}
	if _, err := library.Put(PayItem{Code: " B-2 ", Name: "Second", Unit: "cu.m", Source: "c", Edition: "e"}); err != nil {
		t.Fatal(err)
	}
	if _, err := library.Put(PayItem{Code: "A-1", Name: "First", Unit: "cu.m", Source: "c", Edition: "e"}); err != nil {
		t.Fatal(err)
	}
	if library.Items[0].Code != "A-1" {
		t.Errorf("the library is not in code order: %s first", library.Items[0].Code)
	}
	if _, found := library.Find("b-2"); !found {
		t.Error("a code differing only in case was not found")
	}
	if _, found := library.Find("NOPE"); found {
		t.Error("a code that was never loaded was found")
	}
	// Replacing keeps one row.
	if _, err := library.Put(PayItem{Code: "a-1", Name: "First, corrected", Unit: "cu.m", Source: "c", Edition: "e"}); err != nil {
		t.Fatal(err)
	}
	if len(library.Items) != 2 {
		t.Errorf("replacing an item added a row: %d items", len(library.Items))
	}
	found, _ := library.Find("A-1")
	if found.Name != "First, corrected" {
		t.Errorf("the item was not replaced: %q", found.Name)
	}
	if !library.Remove("A-1") || library.Remove("A-1") {
		t.Error("Remove did not report what it did")
	}
}

func TestLibraryUnverified(t *testing.T) {
	library := testLibrary()
	unverified := library.Unverified()
	if len(unverified) != 1 || unverified[0] != "TEST-UNVER" {
		t.Errorf("unverified = %v, want just TEST-UNVER", unverified)
	}
}

func TestNormaliseIsSafeOnAFreshDesk(t *testing.T) {
	desk := &Desk{}
	desk.Normalise()
	if desk.Library.Items == nil || desk.Ceilings.Brackets == nil || desk.Estimate.Items == nil {
		t.Error("Normalise left a nil slice behind for the rest of the tool to trip over")
	}
	// And an abstract of a fresh desk must not panic or claim completeness.
	abstract := desk.Abstract()
	if abstract.Complete {
		t.Error("a fresh desk produced a complete abstract")
	}
}
