package dupa

import (
	"fmt"
	"sort"
	"strings"
)

// OCM AND PROFIT ARE CEILINGS, NOT PARAMETERS — AND THIS TOOL DOES NOT KNOW THEM.
//
// A DUPA adds overhead, contingencies and miscellaneous (OCM) and profit on top
// of the direct cost. In Philippine public works those markups are not a matter
// of what a contractor feels like charging: the department prescribes maximum
// allowable percentages, and the percentages differ by the amount of the
// contract — a small contract is allowed a larger proportional markup than a
// large one, because the fixed overhead does not shrink with the job.
//
// This tool ships no ceiling figures. The percentages are set by departmental
// issuance and they are revised, and a wrong ceiling here is a bid that either
// gets rejected for exceeding a cap or is left money on the table. So the
// ceilings are a table YOU fill in, from the issuance that is current when you
// bid, each bracket carrying the issuance you read it in.
//
// What the tool does with them:
//
//   - It picks the bracket that covers your contract amount and shows you which
//     one it picked and what you told it that bracket allows.
//   - If your markup exceeds that ceiling it says so, in the output, as a
//     blocking fault. It does NOT silently clamp your figure down to the cap,
//     because a figure you did not type is not a figure you can defend; and it
//     does NOT silently accept it, because a bid over the cap is a bid thrown
//     out.
//   - If no bracket covers the amount — because the table is empty, or has a gap
//     — it says exactly that. It never treats "no ceiling found" as "no ceiling
//     exceeded". That reading is the single most dangerous thing a compliance
//     check can do.

// MarkupBase is what the OCM and profit percentages are taken OF. Both
// conventions are in circulation and they give different totals, so the tool
// refuses to pick for you: you set it from the issuance you are working to, and
// every sheet prints which one was used.
type MarkupBase string

const (
	// OnDirect takes both OCM and profit as a percentage of the direct cost.
	OnDirect MarkupBase = "direct"
	// OnDirectPlusOCM takes OCM of the direct cost, then profit of the direct
	// cost plus the OCM already added.
	OnDirectPlusOCM MarkupBase = "direct-plus-ocm"
)

// ParseMarkupBase reads a markup base, rejecting anything else.
func ParseMarkupBase(raw string) (MarkupBase, error) {
	switch MarkupBase(strings.ToLower(strings.TrimSpace(raw))) {
	case OnDirect:
		return OnDirect, nil
	case OnDirectPlusOCM:
		return OnDirectPlusOCM, nil
	}
	return "", fmt.Errorf("%q is not a markup basis: use %q (both markups on the direct cost) or %q (profit on direct cost plus OCM)", raw, OnDirect, OnDirectPlusOCM)
}

// Label is how the basis reads on a sheet.
func (b MarkupBase) Label() string {
	switch b {
	case OnDirect:
		return "OCM and profit both taken on the direct cost"
	case OnDirectPlusOCM:
		return "OCM on the direct cost, profit on the direct cost plus OCM"
	}
	return string(b)
}

// CeilingBracket is one row of the ceiling table: for a contract amount up to
// UpTo, the maximum OCM and profit percentages the issuance allows.
//
// UpTo is the inclusive top of the bracket. The highest bracket is written with
// UpTo of zero, meaning "and above" — the open top end.
type CeilingBracket struct {
	UpTo     Centavos `json:"upTo"` // inclusive upper bound; 0 means this is the open top bracket
	OCMBp    int      `json:"ocmBp"`
	ProfitBp int      `json:"profitBp"`
	Source   string   `json:"source"` // the issuance you read these in
}

// Label describes the bracket's range in words.
func (b CeilingBracket) Label() string {
	if b.UpTo == 0 {
		return "above every bracket below it"
	}
	return "up to PHP " + FormatPeso(b.UpTo)
}

// Validate refuses a bracket that could not be used honestly.
func (b CeilingBracket) Validate() error {
	if b.UpTo < 0 {
		return fmt.Errorf("a bracket cannot end at a negative amount")
	}
	if err := CheckAmount(b.UpTo); err != nil {
		return err
	}
	if b.OCMBp < 0 || b.ProfitBp < 0 {
		return fmt.Errorf("a ceiling cannot be negative")
	}
	if b.OCMBp > MaxBp || b.ProfitBp > MaxBp {
		return fmt.Errorf("%s is not a ceiling this tool will work with", FormatBp(max(b.OCMBp, b.ProfitBp)))
	}
	if strings.TrimSpace(b.Source) == "" {
		return fmt.Errorf("a ceiling bracket needs the issuance you read it in; this tool ships no ceiling figures of its own")
	}
	return nil
}

// Ceilings is the whole ceiling table, as the estimator entered it.
type Ceilings struct {
	Brackets []CeilingBracket `json:"brackets"`
	Note     string           `json:"note,omitempty"`
}

// Put adds or replaces the bracket with this upper bound and keeps the table in
// order, lowest bracket first with the open bracket last.
func (c *Ceilings) Put(bracket CeilingBracket) error {
	bracket.Source = strings.TrimSpace(bracket.Source)
	if err := bracket.Validate(); err != nil {
		return err
	}
	for i, existing := range c.Brackets {
		if existing.UpTo == bracket.UpTo {
			c.Brackets[i] = bracket
			return nil
		}
	}
	c.Brackets = append(c.Brackets, bracket)
	c.sort()
	return nil
}

// Remove drops the bracket with this upper bound, reporting whether there was
// one.
func (c *Ceilings) Remove(upTo Centavos) bool {
	for i, bracket := range c.Brackets {
		if bracket.UpTo == upTo {
			c.Brackets = append(c.Brackets[:i], c.Brackets[i+1:]...)
			return true
		}
	}
	return false
}

func (c *Ceilings) sort() {
	sort.SliceStable(c.Brackets, func(i, j int) bool {
		left, right := c.Brackets[i].UpTo, c.Brackets[j].UpTo
		if left == 0 {
			return false // the open bracket always sorts last
		}
		if right == 0 {
			return true
		}
		return left < right
	})
}

// Normalise tidies a table loaded from disk.
func (c *Ceilings) Normalise() {
	if c.Brackets == nil {
		c.Brackets = []CeilingBracket{}
	}
	c.sort()
}

// Bracket picks the bracket covering a contract amount. The second result is
// false when the table has no bracket for it, which the caller must report as a
// fault and never as a pass.
func (c *Ceilings) Bracket(amount Centavos) (CeilingBracket, bool) {
	if amount < 0 {
		return CeilingBracket{}, false
	}
	for _, bracket := range c.Brackets {
		if bracket.UpTo != 0 && amount <= bracket.UpTo {
			return bracket, true
		}
	}
	for _, bracket := range c.Brackets {
		if bracket.UpTo == 0 {
			return bracket, true
		}
	}
	return CeilingBracket{}, false
}

// CeilingCheck is the result of testing one estimate's markups against the
// ceiling table — the whole of it, including the case where there is no ceiling
// to test against, which is reported rather than passed over.
type CeilingCheck struct {
	// ContractAmount is the amount the bracket was chosen against: the figure
	// the estimator entered, not a figure the tool worked out, because the
	// bracket has to be known before the markups it caps can be applied.
	ContractAmount Centavos `json:"contractAmount"`

	Configured bool   `json:"configured"` // a bracket was found
	Reason     string `json:"reason"`     // why not, when Configured is false

	Bracket CeilingBracket `json:"bracket"`

	OCMBp    int `json:"ocmBp"`    // what the estimate applies
	ProfitBp int `json:"profitBp"` // what the estimate applies

	OCMOver    bool `json:"ocmOver"`
	ProfitOver bool `json:"profitOver"`
}

// Exceeded is whether either markup is above the ceiling the operator set.
func (c CeilingCheck) Exceeded() bool { return c.OCMOver || c.ProfitOver }

// CheckCeilings tests an estimate's markups against the table. It never alters
// the markups: clamping a figure the estimator did not type would produce a
// price they could not account for in front of a bids and awards committee.
func (c *Ceilings) CheckCeilings(contractAmount Centavos, ocmBp, profitBp int) CeilingCheck {
	out := CeilingCheck{ContractAmount: contractAmount, OCMBp: ocmBp, ProfitBp: profitBp}
	switch {
	case contractAmount <= 0:
		out.Reason = "no contract amount has been entered, so no ceiling bracket can be chosen — OCM and profit ceilings in Philippine public works vary by the amount of the contract"
		return out
	case len(c.Brackets) == 0:
		out.Reason = "the ceiling table is empty — this tool ships no OCM or profit ceiling figures, so enter the brackets from the issuance that is current for your bid"
		return out
	}
	bracket, found := c.Bracket(contractAmount)
	if !found {
		out.Reason = fmt.Sprintf("no bracket in your table covers a contract amount of PHP %s — the highest bracket ends at PHP %s and there is no open bracket above it", FormatPeso(contractAmount), FormatPeso(c.highest()))
		return out
	}
	out.Configured = true
	out.Bracket = bracket
	out.OCMOver = ocmBp > bracket.OCMBp
	out.ProfitOver = profitBp > bracket.ProfitBp
	return out
}

func (c *Ceilings) highest() Centavos {
	var top Centavos
	for _, bracket := range c.Brackets {
		if bracket.UpTo > top {
			top = bracket.UpTo
		}
	}
	return top
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
