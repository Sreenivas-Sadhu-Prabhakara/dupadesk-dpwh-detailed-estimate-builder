package dupa

import (
	"fmt"
	"strings"
)

// The abstract of bid: every pay item's unit price and extended amount, and the
// one figure the whole estimate exists to produce.
//
// THE TOTAL RECONCILES OR THE ABSTRACT DOES NOT GO OUT. The total is the sum of
// the extended amounts and nothing else — it is not stored, not accumulated as
// the estimate is edited, and not carried over from a previous version. It is
// added up from the rows every time the abstract is built, and a test adds the
// rows up independently and compares. A bid whose total does not equal the sum
// of its items is a bid a committee rejects on sight, and it is the easiest
// defect in the world to ship: all it takes is one stored running total that an
// edit forgot to update.
//
// AN UNPRICED ITEM DOES NOT COUNT AS NOUGHT. An item the library cannot price
// contributes nothing to the total — and the abstract says, in its own fields
// and on its face, that the total is INCOMPLETE and how many items are missing
// from it. An incomplete total that reads as a finished one is the way a
// contractor underbids a job by the cost of the item nobody noticed was blank.

// Estimate is one detailed estimate: the project it is for, the markups being
// applied to it, and the bill of quantities.
type Estimate struct {
	Project  string `json:"project"`
	Location string `json:"location"`
	// Reference is the estimator's own reference for the contract — a bid
	// number, a project ID, whatever they file it under. The tool asserts no
	// format for it.
	Reference  string `json:"reference"`
	PreparedBy string `json:"preparedBy"`
	// AsOf is the date the prices are as of, as the estimator typed it. It is
	// text, not a parsed date, because it appears on the sheet and nothing in
	// the tool calculates with it.
	AsOf string `json:"asOf"`

	// ContractAmount is the amount the OCM and profit ceiling bracket is read
	// against — the approved budget for the contract, or whatever figure your
	// issuance says the brackets apply to. The estimator enters it; the tool
	// does NOT derive it from the abstract, because the bracket has to be known
	// before the markups it caps can be applied, and deriving it from a total
	// that depends on those markups would be circular.
	ContractAmount Centavos `json:"contractAmount"`

	Markups Markups   `json:"markups"`
	Items   []Request `json:"items"`
}

// Normalise tidies an estimate loaded from disk.
func (e *Estimate) Normalise() {
	e.Project = strings.TrimSpace(e.Project)
	e.Location = strings.TrimSpace(e.Location)
	e.Reference = strings.TrimSpace(e.Reference)
	e.PreparedBy = strings.TrimSpace(e.PreparedBy)
	e.AsOf = strings.TrimSpace(e.AsOf)
	if e.Items == nil {
		e.Items = []Request{}
	}
	for i := range e.Items {
		e.Items[i].Code = strings.TrimSpace(e.Items[i].Code)
		e.Items[i].Unit = strings.TrimSpace(e.Items[i].Unit)
	}
}

// PutItem adds or replaces a bill line by pay item code.
func (e *Estimate) PutItem(request Request) (Request, error) {
	request.Code = strings.TrimSpace(request.Code)
	request.Unit = strings.TrimSpace(request.Unit)
	if request.Code == "" {
		return Request{}, fmt.Errorf("a bill line needs a pay item number")
	}
	if err := CheckQty(request.Quantity); err != nil {
		return Request{}, err
	}
	wanted := normaliseCode(request.Code)
	for i, existing := range e.Items {
		if normaliseCode(existing.Code) == wanted {
			e.Items[i] = request
			return request, nil
		}
	}
	e.Items = append(e.Items, request)
	return request, nil
}

// RemoveItem drops a bill line, reporting whether there was one.
func (e *Estimate) RemoveItem(code string) bool {
	wanted := normaliseCode(code)
	for i, item := range e.Items {
		if normaliseCode(item.Code) == wanted {
			e.Items = append(e.Items[:i], e.Items[i+1:]...)
			return true
		}
	}
	return false
}

// Row is one line of the abstract: the analysis behind it, flattened to what a
// bid form shows. The whole Analysis travels with it so the sheet can print the
// derivation under the row without a second lookup.
type Row struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Unit      string   `json:"unit"`
	Quantity  Qty      `json:"quantity"`
	UnitPrice Centavos `json:"unitPrice"`
	Extended  Centavos `json:"extended"`
	Priced    bool     `json:"priced"`

	Analysis Analysis `json:"analysis"`
}

// Abstract is the whole estimate priced: every row, the total, and an honest
// account of what the total does and does not include.
type Abstract struct {
	Project    string `json:"project"`
	Location   string `json:"location"`
	Reference  string `json:"reference"`
	PreparedBy string `json:"preparedBy"`
	AsOf       string `json:"asOf"`

	// LibraryEdition is the edition stamp of the pay-item library these prices
	// came out of, printed on the sheet so a DUPA found later says what it was
	// built from.
	LibraryEdition string `json:"libraryEdition"`

	Base     MarkupBase `json:"base"`
	OCMBp    int        `json:"ocmBp"`
	ProfitBp int        `json:"profitBp"`

	ContractAmount Centavos     `json:"contractAmount"`
	Ceiling        CeilingCheck `json:"ceiling"`

	Rows []Row `json:"rows"`

	// Direct, OCM and Profit are the estimate-wide subtotals, each the sum of
	// the priced rows' own figures. They are shown so the estimate can be read
	// at a glance; the total does not come from them.
	Direct Centavos `json:"direct"`
	OCM    Centavos `json:"ocm"`
	Profit Centavos `json:"profit"`

	// Total is the sum of the extended amounts of the PRICED rows, and nothing
	// else.
	Total Centavos `json:"total"`

	PricedItems   int      `json:"pricedItems"`
	UnpricedItems int      `json:"unpricedItems"`
	UnpricedCodes []string `json:"unpricedCodes"`

	// Complete is whether every bill line produced a price. When it is false the
	// total is an undercount by an unknown amount and every sheet says so.
	Complete bool `json:"complete"`
	// Draft is whether anything at all stops this being submitted as it stands.
	Draft bool `json:"draft"`

	Flags []Flag `json:"flags"`
}

// Build prices a whole estimate against a library and a ceiling table.
func Build(library *Library, ceilings *Ceilings, estimate Estimate) Abstract {
	out := Abstract{
		Project:        estimate.Project,
		Location:       estimate.Location,
		Reference:      estimate.Reference,
		PreparedBy:     estimate.PreparedBy,
		AsOf:           estimate.AsOf,
		LibraryEdition: library.Edition,
		Base:           estimate.Markups.Base,
		OCMBp:          estimate.Markups.OCMBp,
		ProfitBp:       estimate.Markups.ProfitBp,
		ContractAmount: estimate.ContractAmount,
		Ceiling:        ceilings.CheckCeilings(estimate.ContractAmount, estimate.Markups.OCMBp, estimate.Markups.ProfitBp),
		Rows:           []Row{},
		UnpricedCodes:  []string{},
		Flags:          []Flag{},
	}

	if len(estimate.Items) == 0 {
		out.Flags = append(out.Flags, warning(FlagNoData,
			"this estimate has no bill of quantities yet, so its total is PHP 0.00 because there is nothing in it — not because the work is free."))
	}

	for _, request := range estimate.Items {
		analysis := Analyse(library, ceilings, estimate.Markups, estimate.ContractAmount, request)
		row := Row{
			Code:      analysis.Code,
			Name:      analysis.Name,
			Unit:      analysis.Unit,
			Quantity:  request.Quantity,
			UnitPrice: analysis.UnitPrice,
			Extended:  analysis.Extended,
			Priced:    analysis.Priced,
			Analysis:  analysis,
		}
		if analysis.Priced {
			out.PricedItems++
			out.Direct += analysis.Direct
			out.OCM += analysis.OCM
			out.Profit += analysis.Profit
		} else {
			out.UnpricedItems++
			out.UnpricedCodes = append(out.UnpricedCodes, row.Code)
		}
		out.Rows = append(out.Rows, row)
	}

	// The total, added up from the rows. Nothing else writes to it.
	for _, row := range out.Rows {
		if row.Priced {
			out.Total += row.Extended
		}
	}

	out.Complete = out.UnpricedItems == 0 && len(estimate.Items) > 0
	if out.UnpricedItems > 0 {
		out.Flags = append(out.Flags, blocking(FlagNoData,
			"%d of %d pay items could not be priced (%s). The total below is an UNDERCOUNT: it is the sum of the %d items that could be priced, and it is missing the cost of the rest entirely.",
			out.UnpricedItems, len(out.Rows), strings.Join(out.UnpricedCodes, ", "), out.PricedItems))
	}

	switch {
	case !out.Ceiling.Configured:
		out.Flags = append(out.Flags, warning(FlagNoCeiling,
			"OCM and profit were not checked against any ceiling: %s. Nothing was compared, so nothing was cleared.", out.Ceiling.Reason))
	case out.Ceiling.Exceeded():
		out.Flags = append(out.Flags, blocking(FlagOverCeiling, "%s", ceilingMessage(out.Ceiling)))
	}

	if unverified := unverifiedCodes(out.Rows); len(unverified) > 0 {
		out.Flags = append(out.Flags, warning(FlagUnverified,
			"%d pay item(s) carry constants nobody has verified against their source (%s). This estimate stays a DRAFT until each one is confirmed.",
			len(unverified), strings.Join(unverified, ", ")))
	}

	if strings.TrimSpace(library.Edition) == "" {
		out.Flags = append(out.Flags, warning(FlagUnverified,
			"the pay-item library carries no edition stamp, so these sheets cannot say which references they were built from. Set it under the library settings."))
	}

	out.Draft = !out.Complete || len(out.Flags) > 0
	return out
}

// Blocked is whether a fault stops this abstract being submitted at all, as
// against merely needing to be read first.
func (a Abstract) Blocked() bool {
	for _, flag := range a.Flags {
		if flag.Severity == Blocking {
			return true
		}
	}
	return false
}

// SumExtended adds the priced rows up independently of Total. Build uses Total;
// this exists so a test — and the interface's own reconciliation line — can
// re-add the rows and compare, which is the check that catches a total that
// stopped being the sum of its parts.
func (a Abstract) SumExtended() Centavos {
	var sum Centavos
	for _, row := range a.Rows {
		if row.Priced {
			sum += row.Extended
		}
	}
	return sum
}

// Reconciles is whether the printed total equals the sum of the rows.
func (a Abstract) Reconciles() bool { return a.Total == a.SumExtended() }

func unverifiedCodes(rows []Row) []string {
	var out []string
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Analysis.Code == "" || row.Analysis.Verified || seen[row.Analysis.Code] {
			continue
		}
		// An item that could not be found at all is reported as missing, not as
		// unverified: the two faults read very differently to an estimator.
		if !row.Priced && !row.Analysis.hasFlag(FlagUnverified) {
			continue
		}
		seen[row.Analysis.Code] = true
		out = append(out, row.Analysis.Code)
	}
	return out
}

func (a Analysis) hasFlag(code string) bool {
	for _, flag := range a.Flags {
		if flag.Code == code {
			return true
		}
	}
	return false
}
