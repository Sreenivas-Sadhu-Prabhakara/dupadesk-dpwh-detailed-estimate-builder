package dupa

import (
	"fmt"
	"strings"
)

// THE ARITHMETIC CHAIN. This file is the tool.
//
//	quantity x the pay item's constants
//	    -> labour + equipment + materials      (each line shown with its own derivation)
//	    = direct cost
//	    + OCM                                  (of the base the estimator set)
//	    + profit                               (of the base the estimator set)
//	    = total cost for the quantity
//	    / quantity                             = UNIT PRICE, rounded to the centavo
//	    x quantity                             = extended amount on the bid form
//
// Two things about this chain are worth stating before the code.
//
// ROUNDING BASIS. The unit price is rounded to the centavo FIRST, and the
// extended amount is that rounded unit price multiplied by the quantity. That
// is the unit-price basis, and it is the one the tool uses everywhere. It
// matters because the other basis — carry the analysis total unrounded and round
// only the extended amount — gives a different total on a long bill of
// quantities, by a few centavos an item. The unit-price basis is chosen because
// it is the one a bid form can be checked against: a committee multiplies the
// unit price you wrote by the quantity in the bill, and gets exactly the
// extended amount you wrote. Where the two bases differ, the tool shows the
// difference as a named figure rather than hiding it.
//
// NOTHING IS PRICED ON MISSING DATA. Every fault below is a Flag. A blocking
// flag means the analysis carries no unit price at all — Priced is false and
// the sheets print a dash. There is no path through this file that turns a
// missing constant, an unloaded pay item or an impossible quantity into a price
// of nought, because a nought price on a bid form reads as a free pay item and
// a contractor who submits one is bound by it.

// Severity separates a fault that stops a price from a fault that only has to
// be read before signing.
type Severity string

const (
	// Blocking means no unit price can honestly be produced.
	Blocking Severity = "blocking"
	// Warning means the figure stands but the estimator must read this first.
	Warning Severity = "warning"
)

// Flag is one named fault, surfaced loudly. Code is stable so the interface can
// style it; Message is written for the estimator.
type Flag struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Message  string   `json:"message"`
}

// The flag codes. Every one of them exists because the alternative was a number
// that looked right.
const (
	FlagNoData        = "no-data"        // nothing loaded for this pay item
	FlagNoConstants   = "no-constants"   // the item exists but carries no labour, equipment or material
	FlagNoOutput      = "no-output"      // hourly resources with no output per hour to divide by
	FlagBadQuantity   = "bad-quantity"   // zero or negative quantity
	FlagUnitMismatch  = "unit-mismatch"  // the bill's unit is not the pay item's unit
	FlagUnverified    = "unverified"     // the constants have not been checked against the operator's own copy
	FlagOverCeiling   = "over-ceiling"   // a markup is above the ceiling the operator configured
	FlagNoCeiling     = "no-ceiling"     // no ceiling bracket covers this contract amount
	FlagNoMarkupBase  = "no-markup-base" // the estimator has not said what the markups are taken of
	FlagArithmetic    = "arithmetic"     // a figure too large for the tool to work with
	FlagRoundingDrift = "rounding"       // the two rounding bases disagree on this item
)

func blocking(code, format string, args ...any) Flag {
	return Flag{Severity: Blocking, Code: code, Message: fmt.Sprintf(format, args...)}
}

func warning(code, format string, args ...any) Flag {
	return Flag{Severity: Warning, Code: code, Message: fmt.Sprintf(format, args...)}
}

// Line is one costed row of a unit price analysis, carrying the arithmetic that
// produced it in words. The derivation is not decoration: a bids and awards
// committee can ask how a figure was arrived at, and an estimator who can only
// say "the software said so" is an estimator in trouble.
type Line struct {
	Kind ResourceKind `json:"kind"`
	Name string       `json:"name"`
	Unit string       `json:"unit"`

	Count    Qty      `json:"count"`    // crew members, machines, or material per unit of output
	Quantity Qty      `json:"quantity"` // crew-hours or machine-hours, or the material consumed
	Rate     Centavos `json:"rate"`     // per hour, or per unit of material
	Amount   Centavos `json:"amount"`

	Derivation string `json:"derivation"`
}

// Group is a costed cost group with its subtotal — the three blocks a DUPA
// sheet subtotals separately.
type Group struct {
	Kind     ResourceKind `json:"kind"`
	Label    string       `json:"label"`
	Lines    []Line       `json:"lines"`
	Subtotal Centavos     `json:"subtotal"`
}

// Markups is what the estimator is applying, and what they told the tool the
// ceiling is. It travels with the estimate, not with the library.
type Markups struct {
	Base     MarkupBase `json:"base"`
	OCMBp    int        `json:"ocmBp"`
	ProfitBp int        `json:"profitBp"`
}

// Analysis is one pay item's detailed unit price analysis: every line, every
// subtotal, every markup with the base it was taken of, the unit price, and
// every fault found on the way.
type Analysis struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Unit string `json:"unit"`

	// What the constants were attributed to, carried onto every sheet.
	Source   string `json:"source"`
	Edition  string `json:"edition"`
	Verified bool   `json:"verified"`

	Quantity      Qty `json:"quantity"`
	OutputPerHour Qty `json:"outputPerHour"`
	CrewHours     Qty `json:"crewHours"` // hours the set works to produce Quantity

	Groups []Group `json:"groups"`

	Labour    Centavos `json:"labour"`
	Equipment Centavos `json:"equipment"`
	Materials Centavos `json:"materials"`
	Direct    Centavos `json:"direct"`

	Base       MarkupBase `json:"base"`
	OCMBp      int        `json:"ocmBp"`
	OCMBase    Centavos   `json:"ocmBase"`
	OCM        Centavos   `json:"ocm"`
	ProfitBp   int        `json:"profitBp"`
	ProfitBase Centavos   `json:"profitBase"`
	Profit     Centavos   `json:"profit"`

	Total     Centavos `json:"total"`     // direct + OCM + profit, for Quantity
	UnitPrice Centavos `json:"unitPrice"` // Total / Quantity, rounded to the centavo
	Extended  Centavos `json:"extended"`  // UnitPrice x Quantity — what goes on the bid form

	// RoundingDrift is Extended minus Total: what the rounding basis costs on
	// this item. Usually nought or a centavo or two. Shown, never hidden.
	RoundingDrift Centavos `json:"roundingDrift"`

	Priced bool   `json:"priced"`
	Flags  []Flag `json:"flags"`
}

// Draft is whether anything about this analysis stops it being submitted as it
// stands: an unpriced item, or constants nobody has verified.
func (a Analysis) Draft() bool { return !a.Priced || len(a.Flags) > 0 }

// Blocked is whether a fault stopped the price outright.
func (a Analysis) Blocked() bool {
	for _, flag := range a.Flags {
		if flag.Severity == Blocking {
			return true
		}
	}
	return false
}

// Request is one line of the bill of quantities: which pay item, how much of it,
// and in what unit the bill states it. The unit travels with the quantity on
// purpose — a bill that says 120 cu.m against a pay item measured in square
// metres is a mistake worth hundreds of thousands of pesos, and the only way to
// catch it is to carry both units and compare them.
type Request struct {
	Code     string `json:"code"`
	Quantity Qty    `json:"quantity"`
	Unit     string `json:"unit"`
}

// Analyse builds the unit price analysis for one bill line against the library.
//
// It returns an Analysis in every case, including every failure case: the
// caller gets a sheet that says what is wrong with it, not an error it might
// log and forget. Nothing is ever priced at nought because something was
// missing.
func Analyse(library *Library, ceilings *Ceilings, markups Markups, contractAmount Centavos, request Request) Analysis {
	out := Analysis{
		Code:     strings.TrimSpace(request.Code),
		Unit:     strings.TrimSpace(request.Unit),
		Quantity: request.Quantity,
		Base:     markups.Base,
		OCMBp:    markups.OCMBp,
		ProfitBp: markups.ProfitBp,
		Groups:   []Group{},
		Flags:    []Flag{},
	}

	item, found := library.Find(request.Code)
	if !found {
		out.Flags = append(out.Flags, blocking(FlagNoData,
			"no Blue Book data for pay item %q: nothing is loaded in your library under that item number, so this tool has no labour, equipment or material constants to price it from. It will not guess them.",
			out.Code))
		return out
	}

	out.Code = item.Code
	out.Name = item.Name
	out.Source = item.Source
	out.Edition = item.Edition
	out.Verified = item.Verified
	out.OutputPerHour = item.OutputPerHour
	if out.Unit == "" {
		out.Unit = item.Unit
	}

	if !item.Verified {
		out.Flags = append(out.Flags, warning(FlagUnverified,
			"pay item %s has not been verified: its constants are recorded as coming from %q (%s), but nobody has confirmed them against that copy. Every sheet built from it is stamped DRAFT.",
			item.Code, item.Source, item.Edition))
	}

	if !sameUnit(request.Unit, item.Unit) && strings.TrimSpace(request.Unit) != "" {
		out.Flags = append(out.Flags, blocking(FlagUnitMismatch,
			"the bill of quantities states pay item %s in %s, but the pay item in your library is measured in %s. One of the two is wrong and this tool will not reconcile them for you.",
			item.Code, strings.TrimSpace(request.Unit), item.Unit))
	}

	if request.Quantity <= 0 {
		out.Flags = append(out.Flags, blocking(FlagBadQuantity,
			"pay item %s carries a quantity of %s. A unit price cannot be worked out for a quantity of nought or less, and this tool will not report one as free.",
			item.Code, request.Quantity))
	} else if err := CheckQty(request.Quantity); err != nil {
		out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
	}

	if !item.HasConstants() {
		out.Flags = append(out.Flags, blocking(FlagNoConstants,
			"pay item %s is in your library but carries no labour, equipment or material constants yet. Load them from your own copy of the references before pricing it.",
			item.Code))
	}

	if item.NeedsOutput() && item.OutputPerHour <= 0 {
		out.Flags = append(out.Flags, blocking(FlagNoOutput,
			"pay item %s has hourly rates for its crew or equipment but no output per hour, so there is nothing to divide them by: an hourly rate alone says nothing about the cost of one %s.",
			item.Code, item.Unit))
	}

	if markups.Base == "" {
		out.Flags = append(out.Flags, blocking(FlagNoMarkupBase,
			"the estimate does not say what OCM and profit are taken of. Both conventions are in circulation and they give different totals, so set the basis from the issuance you are working to."))
	} else if _, err := ParseMarkupBase(string(markups.Base)); err != nil {
		out.Flags = append(out.Flags, blocking(FlagNoMarkupBase, "%v", err))
	}

	check := ceilings.CheckCeilings(contractAmount, markups.OCMBp, markups.ProfitBp)
	switch {
	case !check.Configured:
		out.Flags = append(out.Flags, warning(FlagNoCeiling,
			"no OCM or profit ceiling was checked: %s. This is NOT a finding that your markups are within the cap — nothing was compared.", check.Reason))
	case check.Exceeded():
		out.Flags = append(out.Flags, blocking(FlagOverCeiling, "%s", ceilingMessage(check)))
	}

	if out.Blocked() {
		return out
	}

	// From here the inputs are sound, so every figure below is derivable.
	if item.NeedsOutput() {
		hours, err := QtyDiv(request.Quantity, item.OutputPerHour)
		if err != nil {
			out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
			return out
		}
		out.CrewHours = hours
	}

	for _, kind := range []ResourceKind{Labour, Equipment, Material} {
		group := Group{Kind: kind, Label: kind.Label(), Lines: []Line{}}
		for _, resource := range item.Resources {
			if resource.Kind != kind {
				continue
			}
			line, err := costLine(resource, item, request.Quantity, out.CrewHours)
			if err != nil {
				out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s, %q: %v", item.Code, resource.Name, err))
				return out
			}
			group.Subtotal += line.Amount
			group.Lines = append(group.Lines, line)
		}
		if err := CheckAmount(group.Subtotal); err != nil {
			out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s, %s: %v", item.Code, group.Label, err))
			return out
		}
		switch kind {
		case Labour:
			out.Labour = group.Subtotal
		case Equipment:
			out.Equipment = group.Subtotal
		case Material:
			out.Materials = group.Subtotal
		}
		if len(group.Lines) > 0 {
			out.Groups = append(out.Groups, group)
		}
	}

	out.Direct = out.Labour + out.Equipment + out.Materials
	if err := CheckAmount(out.Direct); err != nil {
		out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
		return out
	}

	ocm, profit, err := applyMarkups(out.Direct, markups)
	if err != nil {
		out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
		return out
	}
	out.OCMBase, out.OCM = out.Direct, ocm
	out.ProfitBase, out.Profit = out.Direct, profit
	if markups.Base == OnDirectPlusOCM {
		out.ProfitBase = out.Direct + ocm
	}

	out.Total = out.Direct + out.OCM + out.Profit
	if err := CheckAmount(out.Total); err != nil {
		out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
		return out
	}

	unitPrice, err := DivQty(out.Total, request.Quantity)
	if err != nil {
		out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
		return out
	}
	extended, err := MulQty(unitPrice, request.Quantity)
	if err != nil {
		out.Flags = append(out.Flags, blocking(FlagArithmetic, "pay item %s: %v", item.Code, err))
		return out
	}
	out.UnitPrice = unitPrice
	out.Extended = extended
	out.RoundingDrift = extended - out.Total
	out.Priced = true

	if out.RoundingDrift != 0 {
		out.Flags = append(out.Flags, warning(FlagRoundingDrift,
			"rounding the unit price of pay item %s to the centavo moves the extended amount by PHP %s against the unrounded analysis total. The bid form carries the rounded figure, because that is the one a committee can multiply out.",
			item.Code, FormatPeso(out.RoundingDrift)))
	}

	return out
}

// costLine costs one resource row and writes down how.
func costLine(resource Resource, item PayItem, quantity, crewHours Qty) (Line, error) {
	line := Line{
		Kind:  resource.Kind,
		Name:  resource.Name,
		Unit:  resource.Unit,
		Count: resource.Count,
		Rate:  resource.Rate,
	}
	switch resource.Kind {
	case Labour, Equipment:
		hours, err := QtyMul(resource.Count, crewHours)
		if err != nil {
			return Line{}, err
		}
		amount, err := MulQty(resource.Rate, hours)
		if err != nil {
			return Line{}, err
		}
		line.Quantity, line.Amount = hours, amount
		line.Derivation = fmt.Sprintf(
			"%s x %s x %s hr (= %s %s / %s %s per hr) = %s hr x PHP %s/hr = PHP %s",
			resource.Name, resource.Count, crewHours,
			quantity, item.Unit, item.OutputPerHour, item.Unit,
			hours, FormatPeso(resource.Rate), FormatPeso(amount))
	case Material:
		used, err := QtyMul(resource.Count, quantity)
		if err != nil {
			return Line{}, err
		}
		amount, err := MulQty(resource.Rate, used)
		if err != nil {
			return Line{}, err
		}
		line.Quantity, line.Amount = used, amount
		line.Derivation = fmt.Sprintf(
			"%s %s per %s x %s %s = %s %s x PHP %s/%s = PHP %s",
			resource.Count, resource.Unit, item.Unit, quantity, item.Unit,
			used, resource.Unit, FormatPeso(resource.Rate), resource.Unit, FormatPeso(amount))
	default:
		return Line{}, fmt.Errorf("%q is not labour, equipment or material", resource.Kind)
	}
	return line, nil
}

// applyMarkups takes OCM and profit off the base the estimator set. The two
// bases are the whole reason this function exists: taking profit of the direct
// cost and taking it of the direct cost plus OCM are different numbers, and the
// tool asserts neither as the right one.
func applyMarkups(direct Centavos, markups Markups) (ocm, profit Centavos, err error) {
	ocm, err = Pct(direct, markups.OCMBp)
	if err != nil {
		return 0, 0, err
	}
	base := direct
	if markups.Base == OnDirectPlusOCM {
		base = direct + ocm
	}
	profit, err = Pct(base, markups.ProfitBp)
	if err != nil {
		return 0, 0, err
	}
	return ocm, profit, nil
}

func ceilingMessage(check CeilingCheck) string {
	var parts []string
	if check.OCMOver {
		parts = append(parts, fmt.Sprintf("OCM of %s is above the %s ceiling", FormatBp(check.OCMBp), FormatBp(check.Bracket.OCMBp)))
	}
	if check.ProfitOver {
		parts = append(parts, fmt.Sprintf("profit of %s is above the %s ceiling", FormatBp(check.ProfitBp), FormatBp(check.Bracket.ProfitBp)))
	}
	return fmt.Sprintf(
		"%s you recorded for a contract amount of PHP %s (%s, from %q). The tool has NOT reduced your figure to the ceiling: a markup you did not type is one you cannot account for. Change the markup, or correct the bracket if the issuance says otherwise.",
		strings.Join(parts, " and "), FormatPeso(check.ContractAmount), check.Bracket.Label(), check.Bracket.Source)
}

// sameUnit compares units the way a person would: case and surrounding space do
// not make two units different. Nothing cleverer — "cu.m" and "m3" are left as
// different units on purpose, because guessing that they mean the same thing is
// how a tool silently prices the wrong item.
func sameUnit(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
