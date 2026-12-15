package dupa

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// THE ONLY FILE IN THIS TOOL THAT DECIDES WHAT A SHEET LOOKS LIKE.
//
// Both output layouts live here and nowhere else: the detailed unit price
// analysis sheet and the abstract of bid. If a column has to move to match the
// form your procuring entity hands out, it moves in this file, once, and both
// the screen and the download follow.
//
// AND THE LAYOUTS ARE THIS TOOL'S OWN.
//
// The Department of Public Works and Highways prescribes forms for a detailed
// unit price analysis and for the abstract of bid, and bids under Republic Act
// No. 9184 are submitted on the forms in the bidding documents the procuring
// entity issues. This tool could not source those prescribed layouts — not the
// column order, not the headings, not the signature blocks, not the sheet
// references — so it does not reproduce them and does not pretend to.
//
// What it produces is a working sheet: the same arithmetic, laid out so an
// estimator can read and check it, and so it can be typed or pasted onto
// whatever form the bidding documents actually require. Every sheet carries the
// notice below on its face. Nothing here is "ready for submission", and the
// tool does not use that phrase anywhere: the figures may be ready, the FORM is
// yours to check.

// LayoutNotice goes on the face of every sheet the tool produces. It is one
// string so that it cannot be quietly dropped from one output and kept on
// another.
const LayoutNotice = "LAYOUT NOTICE — This sheet uses DUPAdesk's own working layout. It is NOT the DPWH prescribed DUPA form and NOT the prescribed abstract of bid. Check the column order, headings and signature blocks against the forms in the bidding documents your procuring entity issued under RA 9184 before you submit anything. The arithmetic is the tool's; the form is yours."

// DraftStamp goes on any sheet that is not fit to be submitted as it stands.
const DraftStamp = "DRAFT — NOT FOR SUBMISSION"

// RoundingNotice states the rounding basis on the face of every sheet, because
// the other basis gives a different total and a reader cannot tell which was
// used by looking at the figures.
const RoundingNotice = "ROUNDING — Money is held in whole centavos. Every division and percentage rounds half away from zero to the nearest centavo. The unit price is rounded first; the extended amount is that rounded unit price multiplied by the quantity, so a committee multiplying your unit price by the bill quantity gets exactly the extended amount shown."

// ---------- the detailed unit price analysis sheet ----------

// WriteDUPA writes one pay item's analysis as a plain-text sheet. Plain text
// rather than a spreadsheet on purpose: it is the format that can be read in
// twenty years, pasted into any form, and checked line by line without the
// arithmetic being hidden behind a cell reference.
func WriteDUPA(w io.Writer, analysis Analysis, libraryEdition string) error {
	var b strings.Builder

	rule := strings.Repeat("=", 78)
	thin := strings.Repeat("-", 78)

	fmt.Fprintf(&b, "%s\n", rule)
	fmt.Fprintf(&b, "DETAILED UNIT PRICE ANALYSIS (DUPA)\n")
	if analysis.Draft() {
		fmt.Fprintf(&b, "%s\n", DraftStamp)
	}
	fmt.Fprintf(&b, "%s\n", rule)
	fmt.Fprintf(&b, "Pay item      : %s  %s\n", analysis.Code, analysis.Name)
	fmt.Fprintf(&b, "Unit          : %s\n", analysis.Unit)
	fmt.Fprintf(&b, "Quantity      : %s %s\n", analysis.Quantity, analysis.Unit)
	if analysis.OutputPerHour > 0 {
		fmt.Fprintf(&b, "Output        : %s %s per hour  ->  %s hr for this quantity\n",
			analysis.OutputPerHour, analysis.Unit, analysis.CrewHours)
	}
	fmt.Fprintf(&b, "Constants from: %s\n", blank(analysis.Source))
	fmt.Fprintf(&b, "Edition       : %s\n", blank(analysis.Edition))
	fmt.Fprintf(&b, "Verified      : %s\n", yesNo(analysis.Verified))
	if strings.TrimSpace(libraryEdition) != "" {
		fmt.Fprintf(&b, "Library       : %s\n", libraryEdition)
	}
	fmt.Fprintf(&b, "%s\n\n", rule)

	if len(analysis.Flags) > 0 {
		fmt.Fprintf(&b, "FINDINGS\n%s\n", thin)
		for _, flag := range analysis.Flags {
			fmt.Fprintf(&b, "[%s] %s\n", strings.ToUpper(string(flag.Severity)), wrap(flag.Message, 74, "        "))
		}
		fmt.Fprintf(&b, "\n")
	}

	if !analysis.Priced {
		fmt.Fprintf(&b, "NO UNIT PRICE. This pay item was not priced, for the reason(s) above.\n")
		fmt.Fprintf(&b, "It is deliberately left blank rather than shown as PHP 0.00: a nought on a\n")
		fmt.Fprintf(&b, "bid form is an offer to do the work for nothing, and you would be held to it.\n\n")
		fmt.Fprintf(&b, "%s\n\n%s\n", wrap(LayoutNotice, 78, ""), wrap(RoundingNotice, 78, ""))
		_, err := io.WriteString(w, b.String())
		return err
	}

	for _, group := range analysis.Groups {
		fmt.Fprintf(&b, "%s\n%s\n", strings.ToUpper(group.Label), thin)
		fmt.Fprintf(&b, "%-30s %10s %10s %11s %12s\n", "Description", "No./Qty", "Qty used", "Rate PHP", "Amount PHP")
		for _, line := range group.Lines {
			fmt.Fprintf(&b, "%-30s %10s %10s %11s %12s\n",
				trunc(line.Name, 30), line.Count, line.Quantity,
				FormatPeso(line.Rate), FormatPeso(line.Amount))
			fmt.Fprintf(&b, "    %s\n", wrap(line.Derivation, 72, "    "))
		}
		fmt.Fprintf(&b, "%-30s %10s %10s %11s %12s\n\n", "Sub-total "+group.Label, "", "", "", FormatPeso(group.Subtotal))
	}

	fmt.Fprintf(&b, "BUILD-UP\n%s\n", thin)
	fmt.Fprintf(&b, "%-56s %20s\n", "Labour", FormatPeso(analysis.Labour))
	fmt.Fprintf(&b, "%-56s %20s\n", "Equipment", FormatPeso(analysis.Equipment))
	fmt.Fprintf(&b, "%-56s %20s\n", "Materials", FormatPeso(analysis.Materials))
	fmt.Fprintf(&b, "%-56s %20s\n", "DIRECT COST", FormatPeso(analysis.Direct))
	fmt.Fprintf(&b, "%-56s %20s\n",
		fmt.Sprintf("OCM at %s of PHP %s", FormatBp(analysis.OCMBp), FormatPeso(analysis.OCMBase)),
		FormatPeso(analysis.OCM))
	fmt.Fprintf(&b, "%-56s %20s\n",
		fmt.Sprintf("Profit at %s of PHP %s", FormatBp(analysis.ProfitBp), FormatPeso(analysis.ProfitBase)),
		FormatPeso(analysis.Profit))
	fmt.Fprintf(&b, "%-56s %20s\n", "TOTAL COST for "+analysis.Quantity.String()+" "+analysis.Unit, FormatPeso(analysis.Total))
	fmt.Fprintf(&b, "%s\n", thin)
	fmt.Fprintf(&b, "Markup basis  : %s\n", analysis.Base.Label())
	fmt.Fprintf(&b, "%-56s %20s\n",
		fmt.Sprintf("UNIT PRICE  = PHP %s / %s %s", FormatPeso(analysis.Total), analysis.Quantity, analysis.Unit),
		FormatPeso(analysis.UnitPrice))
	fmt.Fprintf(&b, "%-56s %20s\n",
		fmt.Sprintf("EXTENDED    = PHP %s x %s %s", FormatPeso(analysis.UnitPrice), analysis.Quantity, analysis.Unit),
		FormatPeso(analysis.Extended))
	if analysis.RoundingDrift != 0 {
		fmt.Fprintf(&b, "%-56s %20s\n", "  rounding difference against the analysis total", FormatPeso(analysis.RoundingDrift))
	}
	fmt.Fprintf(&b, "%s\n\n", rule)

	fmt.Fprintf(&b, "%s\n\n%s\n", wrap(LayoutNotice, 78, ""), wrap(RoundingNotice, 78, ""))
	_, err := io.WriteString(w, b.String())
	return err
}

// WriteAbstractText writes the whole abstract of bid as a plain-text sheet,
// with every pay item's DUPA under it, so the estimator carries one document
// that answers every question a committee can ask about any figure in it.
func WriteAbstractText(w io.Writer, abstract Abstract) error {
	var b strings.Builder
	rule := strings.Repeat("=", 78)
	thin := strings.Repeat("-", 78)

	fmt.Fprintf(&b, "%s\n", rule)
	fmt.Fprintf(&b, "ABSTRACT OF BID\n")
	if abstract.Draft {
		fmt.Fprintf(&b, "%s\n", DraftStamp)
	}
	fmt.Fprintf(&b, "%s\n", rule)
	fmt.Fprintf(&b, "Project       : %s\n", blank(abstract.Project))
	fmt.Fprintf(&b, "Location      : %s\n", blank(abstract.Location))
	fmt.Fprintf(&b, "Reference     : %s\n", blank(abstract.Reference))
	fmt.Fprintf(&b, "Prepared by   : %s\n", blank(abstract.PreparedBy))
	fmt.Fprintf(&b, "Prices as of  : %s\n", blank(abstract.AsOf))
	fmt.Fprintf(&b, "Library       : %s\n", blank(abstract.LibraryEdition))
	fmt.Fprintf(&b, "Markups       : OCM %s, profit %s (%s)\n",
		FormatBp(abstract.OCMBp), FormatBp(abstract.ProfitBp), abstract.Base.Label())
	fmt.Fprintf(&b, "Ceiling check : %s\n", wrap(ceilingLine(abstract.Ceiling), 62, "                "))
	fmt.Fprintf(&b, "%s\n\n", rule)

	if len(abstract.Flags) > 0 {
		fmt.Fprintf(&b, "FINDINGS\n%s\n", thin)
		for _, flag := range abstract.Flags {
			fmt.Fprintf(&b, "[%s] %s\n", strings.ToUpper(string(flag.Severity)), wrap(flag.Message, 74, "        "))
		}
		fmt.Fprintf(&b, "\n")
	}

	fmt.Fprintf(&b, "%-14s %-26s %-7s %10s %12s %14s\n", "Item", "Description", "Unit", "Quantity", "Unit price", "Amount PHP")
	fmt.Fprintf(&b, "%s\n", thin)
	for _, row := range abstract.Rows {
		unitPrice, amount := "—", "—"
		if row.Priced {
			unitPrice, amount = FormatPeso(row.UnitPrice), FormatPeso(row.Extended)
		}
		fmt.Fprintf(&b, "%-14s %-26s %-7s %10s %12s %14s\n",
			trunc(row.Code, 14), trunc(blank(row.Name), 26), trunc(row.Unit, 7),
			row.Quantity, unitPrice, amount)
	}
	fmt.Fprintf(&b, "%s\n", thin)
	label := "TOTAL"
	if !abstract.Complete {
		label = "TOTAL (INCOMPLETE — " + fmt.Sprint(abstract.UnpricedItems) + " item(s) not priced)"
	}
	fmt.Fprintf(&b, "%-63s %14s\n", label, FormatPeso(abstract.Total))
	fmt.Fprintf(&b, "%-63s %14s\n", "  of which direct cost", FormatPeso(abstract.Direct))
	fmt.Fprintf(&b, "%-63s %14s\n", "  of which OCM", FormatPeso(abstract.OCM))
	fmt.Fprintf(&b, "%-63s %14s\n", "  of which profit", FormatPeso(abstract.Profit))
	fmt.Fprintf(&b, "%s\n", thin)
	fmt.Fprintf(&b, "Reconciliation: the total above is the sum of the %d priced extended\n", abstract.PricedItems)
	fmt.Fprintf(&b, "amounts, re-added: PHP %s. %s\n\n", FormatPeso(abstract.SumExtended()), reconcileWord(abstract.Reconciles()))

	fmt.Fprintf(&b, "%s\n\n%s\n\n", wrap(LayoutNotice, 78, ""), wrap(RoundingNotice, 78, ""))

	for _, row := range abstract.Rows {
		fmt.Fprintf(&b, "\n")
		if err := WriteDUPA(&b, row.Analysis, abstract.LibraryEdition); err != nil {
			return err
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// WriteAbstractCSV writes the abstract as a spreadsheet, for the estimator who
// has to retype it onto a form. The notice rides in the first rows: a CSV
// opened in a spreadsheet loses any footer nobody scrolls to.
func WriteAbstractCSV(w io.Writer, abstract Abstract) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"ABSTRACT OF BID — DUPAdesk working layout"},
		{LayoutNotice},
		{RoundingNotice},
	}
	if abstract.Draft {
		rows = append(rows, []string{DraftStamp})
	}
	if !abstract.Complete {
		rows = append(rows, []string{fmt.Sprintf("TOTAL IS INCOMPLETE: %d of %d pay items could not be priced (%s) and contribute nothing to it.",
			abstract.UnpricedItems, len(abstract.Rows), strings.Join(abstract.UnpricedCodes, " "))})
	}
	rows = append(rows,
		[]string{"Project", abstract.Project},
		[]string{"Location", abstract.Location},
		[]string{"Reference", abstract.Reference},
		[]string{"Prepared by", abstract.PreparedBy},
		[]string{"Prices as of", abstract.AsOf},
		[]string{"Pay-item library edition", abstract.LibraryEdition},
		[]string{"OCM %", FormatBp(abstract.OCMBp)},
		[]string{"Profit %", FormatBp(abstract.ProfitBp)},
		[]string{"Markup basis", abstract.Base.Label()},
		[]string{"Contract amount the ceiling was read against (PHP)", FormatPeso(abstract.ContractAmount)},
		[]string{"Ceiling check", ceilingLine(abstract.Ceiling)},
		[]string{},
		[]string{"Item", "Description", "Unit", "Quantity", "Unit price PHP", "Amount PHP",
			"Labour PHP", "Equipment PHP", "Materials PHP", "Direct PHP", "OCM PHP", "Profit PHP",
			"Constants source", "Edition", "Verified", "Findings"},
	)
	for _, row := range abstract.Rows {
		unitPrice, amount := "", ""
		if row.Priced {
			unitPrice, amount = FormatPeso(row.UnitPrice), FormatPeso(row.Extended)
		}
		rows = append(rows, []string{
			row.Code, row.Name, row.Unit, row.Quantity.String(), unitPrice, amount,
			FormatPeso(row.Analysis.Labour), FormatPeso(row.Analysis.Equipment),
			FormatPeso(row.Analysis.Materials), FormatPeso(row.Analysis.Direct),
			FormatPeso(row.Analysis.OCM), FormatPeso(row.Analysis.Profit),
			row.Analysis.Source, row.Analysis.Edition, yesNo(row.Analysis.Verified),
			flagsText(row.Analysis.Flags),
		})
	}
	total := "TOTAL"
	if !abstract.Complete {
		total = fmt.Sprintf("TOTAL (INCOMPLETE — %d item(s) not priced)", abstract.UnpricedItems)
	}
	rows = append(rows, []string{}, []string{total, "", "", "", "", FormatPeso(abstract.Total)})
	rows = append(rows, []string{"Sum of the priced extended amounts, re-added", "", "", "", "", FormatPeso(abstract.SumExtended())})
	rows = append(rows, []string{"Reconciliation", reconcileWord(abstract.Reconciles())})

	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// ---------- small shared helpers for both layouts ----------

func ceilingLine(check CeilingCheck) string {
	if !check.Configured {
		return "NOT CHECKED — " + check.Reason
	}
	status := "within the ceilings you configured"
	if check.Exceeded() {
		status = "OVER THE CEILING"
	}
	return fmt.Sprintf("%s: bracket %s allows OCM %s / profit %s, from %q",
		status, check.Bracket.Label(), FormatBp(check.Bracket.OCMBp), FormatBp(check.Bracket.ProfitBp), check.Bracket.Source)
}

func reconcileWord(ok bool) string {
	if ok {
		return "It reconciles."
	}
	return "IT DOES NOT RECONCILE — do not submit this; report it as a bug in this tool."
}

func flagsText(flags []Flag) string {
	var parts []string
	for _, flag := range flags {
		parts = append(parts, strings.ToUpper(string(flag.Severity))+": "+flag.Message)
	}
	return strings.Join(parts, " | ")
}

func blank(text string) string {
	if strings.TrimSpace(text) == "" {
		return "—"
	}
	return text
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "NO"
}

func trunc(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}

// wrap breaks a long message onto lines of at most width characters, indenting
// every line after the first. Sheets are read on paper as often as on a screen
// and a finding that runs off the page is a finding nobody reads.
func wrap(text string, width int, indent string) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	line := words[0]
	for _, word := range words[1:] {
		if len([]rune(line))+1+len([]rune(word)) > width {
			lines = append(lines, line)
			line = word
			continue
		}
		line += " " + word
	}
	lines = append(lines, line)
	return strings.Join(lines, "\n"+indent)
}
