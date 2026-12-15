package dupa

import "strings"

// Desk is everything the tool holds for one estimator: their pay-item library,
// their ceiling table, and the estimate they are working on. It is what the
// data file contains.
//
// All three are the estimator's own. The tool ships an empty Desk — no pay
// items, no ceiling brackets, no markup basis — because every figure that could
// go in one is a figure this tool cannot source, and a wrong figure in a bid
// document is worse than a blank one. What the tool ships is the arithmetic.
type Desk struct {
	Library  Library  `json:"library"`
	Ceilings Ceilings `json:"ceilings"`
	Estimate Estimate `json:"estimate"`
}

// New starts an empty desk.
func New() *Desk {
	return &Desk{
		Library:  Library{Items: []PayItem{}},
		Ceilings: Ceilings{Brackets: []CeilingBracket{}},
		Estimate: Estimate{Items: []Request{}},
	}
}

// Normalise tidies a desk loaded from disk so nothing downstream meets a nil
// slice or an untrimmed code.
func (d *Desk) Normalise() {
	d.Library.Normalise()
	d.Ceilings.Normalise()
	d.Estimate.Normalise()
}

// Abstract prices the current estimate against the current library.
func (d *Desk) Abstract() Abstract {
	return Build(&d.Library, &d.Ceilings, d.Estimate)
}

// Analyse builds one pay item's analysis against the current library and the
// estimate's markups, for a quantity given on the spot — the "what would this
// item cost" question, asked before the item is in the bill.
func (d *Desk) Analyse(request Request) Analysis {
	return Analyse(&d.Library, &d.Ceilings, d.Estimate.Markups, d.Estimate.ContractAmount, request)
}

// Readiness is the standing answer to "can this go out?", shown at the top of
// the interface. It is deliberately a list of reasons and not a traffic light:
// the estimator has to see what is unfinished, not a colour.
type Readiness struct {
	Draft    bool     `json:"draft"`
	Blocked  bool     `json:"blocked"`
	Reasons  []string `json:"reasons"`
	Reminder string   `json:"reminder"`
}

// Ready reports what still stops the estimate going out. The form notice is
// always among the reasons, because the form is never something this tool can
// clear: the arithmetic may be finished and the layout still be the wrong one.
func (d *Desk) Ready() Readiness {
	abstract := d.Abstract()
	out := Readiness{
		Draft:    abstract.Draft,
		Blocked:  abstract.Blocked(),
		Reasons:  []string{},
		Reminder: LayoutNotice,
	}
	for _, flag := range abstract.Flags {
		out.Reasons = append(out.Reasons, string(flag.Severity)+": "+flag.Message)
	}
	if strings.TrimSpace(d.Estimate.Project) == "" {
		out.Reasons = append(out.Reasons, "warning: the estimate has no project name on it")
		out.Draft = true
	}
	if len(d.Library.Items) == 0 {
		out.Reasons = append(out.Reasons, "blocking: the pay-item library is empty. This tool ships no Blue Book constants — load them from your own copy of the references before pricing anything.")
		out.Draft, out.Blocked = true, true
	}
	return out
}
