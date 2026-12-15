package dupa

import (
	"fmt"
	"sort"
	"strings"
)

// THE PAY-ITEM LIBRARY IS YOURS, NOT THIS TOOL'S.
//
// A detailed unit price analysis stands on the labour, equipment and material
// constants for the pay item — how many hours a crew of a given make-up takes
// to place a cubic metre, how much cement goes into it. In the Philippines
// those constants come from the DPWH Standard Pay Items and the department's
// published cost-estimate references, which contractors know collectively as
// the Blue Book, and they are revised.
//
// This tool ships NONE of them, and that is deliberate. It cannot verify a
// single constant against a current departmental issuance, and a plausible
// invented breakdown is the worst thing it could produce: it would generate a
// confident, fully derived, signed-looking DUPA that is simply wrong — and the
// contractor would not find out until the bid was lost, or worse, won at a
// loss. An empty library that you have to fill in is safe. A filled one you did
// not check is not.
//
// So the library is a file you populate from your own copy of the references,
// and every pay item in it carries:
//
//   - Source  — where you read the constants, in your own words.
//   - Edition — which edition or issuance that was.
//   - Verified — whether you have checked this item against that copy yourself.
//
// Source and Edition are required: an item without them cannot be saved. An
// item that is not Verified can be saved and priced, but everything derived
// from it is stamped DRAFT and the tool refuses to call it ready to submit.

// ResourceKind separates the three cost groups a DUPA is built from. They are
// kept apart because the DUPA sheet subtotals each one, and because labour and
// equipment are costed per hour against an output while materials are costed
// per unit of output directly.
type ResourceKind string

const (
	// Labour is a crew member, costed at an hourly rate.
	Labour ResourceKind = "labour"
	// Equipment is a machine, costed at an hourly rental or ownership rate.
	Equipment ResourceKind = "equipment"
	// Material is a material, costed per unit of material consumed.
	Material ResourceKind = "material"
)

// ParseResourceKind reads a kind, rejecting anything else loudly.
func ParseResourceKind(raw string) (ResourceKind, error) {
	switch ResourceKind(strings.ToLower(strings.TrimSpace(raw))) {
	case Labour:
		return Labour, nil
	case Equipment:
		return Equipment, nil
	case Material:
		return Material, nil
	}
	return "", fmt.Errorf("%q is not labour, equipment or material", raw)
}

// Label is how the kind appears on a sheet.
func (k ResourceKind) Label() string {
	switch k {
	case Labour:
		return "Labour"
	case Equipment:
		return "Equipment"
	case Material:
		return "Materials"
	}
	return string(k)
}

// Resource is one line of a pay item's constants.
//
// For labour and equipment, Count is how many of them the crew has and Rate is
// the hourly rate; the hours come from the pay item's output per hour. For a
// material, Count is how much of the material one unit of output consumes and
// Rate is the price of one of those.
type Resource struct {
	Kind  ResourceKind `json:"kind"`
	Name  string       `json:"name"`
	Unit  string       `json:"unit"`  // "hr" for labour and equipment; the material's own unit otherwise
	Count Qty          `json:"count"` // crew members, machines, or material per unit of output
	Rate  Centavos     `json:"rate"`  // per hour, or per unit of material
}

// Validate refuses a resource line the arithmetic could not honestly use.
func (r Resource) Validate() error {
	if _, err := ParseResourceKind(string(r.Kind)); err != nil {
		return err
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("a %s line needs a name", r.Kind)
	}
	if strings.TrimSpace(r.Unit) == "" {
		return fmt.Errorf("%q needs a unit", r.Name)
	}
	if r.Count <= 0 {
		return fmt.Errorf("%q has a count of %s; a resource that is not used does not belong in the analysis", r.Name, r.Count)
	}
	if err := CheckQty(r.Count); err != nil {
		return fmt.Errorf("%q: %w", r.Name, err)
	}
	if r.Rate < 0 {
		return fmt.Errorf("%q has a negative rate", r.Name)
	}
	if err := CheckAmount(r.Rate); err != nil {
		return fmt.Errorf("%q: %w", r.Name, err)
	}
	return nil
}

// PayItem is one pay item's constants, as the estimator read them out of their
// own copy of the references and typed them in.
//
// OutputPerHour is the quantity of output the whole crew and equipment set
// produces in one hour, in the item's own unit. It is what turns an hourly rate
// into a cost per unit of output, and a labour or equipment line cannot be
// costed without it — an item carrying crew rates and no output is reported as
// incomplete, never priced at zero.
type PayItem struct {
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Unit          string     `json:"unit"`
	OutputPerHour Qty        `json:"outputPerHour"`
	Resources     []Resource `json:"resources"`

	Source   string `json:"source"`
	Edition  string `json:"edition"`
	Verified bool   `json:"verified"`
	Note     string `json:"note,omitempty"`
}

// Validate refuses a pay item that could not be honestly priced or honestly
// attributed. It deliberately does NOT require any resources: an item recorded
// with its code, name and unit but no constants yet is a legitimate state — it
// is the state the library starts in — and the analysis reports it as having
// no data rather than pricing it.
func (p PayItem) Validate() error {
	if strings.TrimSpace(p.Code) == "" {
		return fmt.Errorf("a pay item needs its item number, as it appears in your own copy")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("pay item %s needs a description", p.Code)
	}
	if strings.TrimSpace(p.Unit) == "" {
		return fmt.Errorf("pay item %s needs a unit of measure", p.Code)
	}
	if strings.TrimSpace(p.Source) == "" {
		return fmt.Errorf("pay item %s needs a source: where did you read these constants? This tool ships none of its own", p.Code)
	}
	if strings.TrimSpace(p.Edition) == "" {
		return fmt.Errorf("pay item %s needs the edition or issuance its constants came from", p.Code)
	}
	if p.OutputPerHour < 0 {
		return fmt.Errorf("pay item %s has a negative output per hour", p.Code)
	}
	if err := CheckQty(p.OutputPerHour); err != nil {
		return fmt.Errorf("pay item %s: %w", p.Code, err)
	}
	seen := map[string]bool{}
	for _, resource := range p.Resources {
		if err := resource.Validate(); err != nil {
			return fmt.Errorf("pay item %s: %w", p.Code, err)
		}
		key := string(resource.Kind) + "\n" + strings.ToLower(strings.TrimSpace(resource.Name))
		if seen[key] {
			return fmt.Errorf("pay item %s lists %q twice under %s", p.Code, resource.Name, resource.Kind)
		}
		seen[key] = true
	}
	return nil
}

// HasConstants is whether anything at all has been loaded for this item. An
// item without constants is the library's empty state, not a free pay item.
func (p PayItem) HasConstants() bool { return len(p.Resources) > 0 }

// NeedsOutput is whether this item has hourly resources, which cannot be costed
// without an output per hour.
func (p PayItem) NeedsOutput() bool {
	for _, resource := range p.Resources {
		if resource.Kind == Labour || resource.Kind == Equipment {
			return true
		}
	}
	return false
}

// Library is the estimator's own collection of pay items.
//
// Edition is the edition stamp for the library as a whole — the one printed on
// every sheet the tool produces, so that a DUPA found in a drawer two years
// later says which references it was built from.
type Library struct {
	Edition string    `json:"edition"`
	Source  string    `json:"source"`
	Items   []PayItem `json:"items"`
}

// Find returns the pay item with this code. The second result is false when
// nothing is loaded under that code, and every caller must act on it: a miss is
// reported as a miss and never becomes a price.
func (l *Library) Find(code string) (PayItem, bool) {
	wanted := normaliseCode(code)
	for _, item := range l.Items {
		if normaliseCode(item.Code) == wanted {
			return item, true
		}
	}
	return PayItem{}, false
}

// Put adds or replaces a pay item, keeping the list in code order.
func (l *Library) Put(item PayItem) (PayItem, error) {
	item.Code = strings.TrimSpace(item.Code)
	item.Name = strings.TrimSpace(item.Name)
	item.Unit = strings.TrimSpace(item.Unit)
	item.Source = strings.TrimSpace(item.Source)
	item.Edition = strings.TrimSpace(item.Edition)
	if err := item.Validate(); err != nil {
		return PayItem{}, err
	}
	if item.Resources == nil {
		item.Resources = []Resource{}
	}
	wanted := normaliseCode(item.Code)
	for i, existing := range l.Items {
		if normaliseCode(existing.Code) == wanted {
			l.Items[i] = item
			return item, nil
		}
	}
	l.Items = append(l.Items, item)
	l.sort()
	return item, nil
}

// Remove drops a pay item. It reports whether there was one to drop.
func (l *Library) Remove(code string) bool {
	wanted := normaliseCode(code)
	for i, item := range l.Items {
		if normaliseCode(item.Code) == wanted {
			l.Items = append(l.Items[:i], l.Items[i+1:]...)
			return true
		}
	}
	return false
}

// Unverified lists the codes of every item the operator has not yet confirmed
// against their own copy. The interface shows this count as a standing warning,
// because it is the count that decides whether an estimate can leave DRAFT.
func (l *Library) Unverified() []string {
	var out []string
	for _, item := range l.Items {
		if !item.Verified {
			out = append(out, item.Code)
		}
	}
	sort.Strings(out)
	return out
}

func (l *Library) sort() {
	sort.SliceStable(l.Items, func(i, j int) bool {
		return normaliseCode(l.Items[i].Code) < normaliseCode(l.Items[j].Code)
	})
}

// Normalise tidies a library loaded from disk so the rest of the tool never has
// to deal with a nil slice or an untrimmed code.
func (l *Library) Normalise() {
	l.Edition = strings.TrimSpace(l.Edition)
	l.Source = strings.TrimSpace(l.Source)
	if l.Items == nil {
		l.Items = []PayItem{}
	}
	for i := range l.Items {
		l.Items[i].Code = strings.TrimSpace(l.Items[i].Code)
		if l.Items[i].Resources == nil {
			l.Items[i].Resources = []Resource{}
		}
	}
	l.sort()
}

// normaliseCode compares item numbers the way an estimator would: case and
// surrounding space do not make two codes different, but nothing inside the
// code is touched, because a DPWH item number's own punctuation is part of it.
func normaliseCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
