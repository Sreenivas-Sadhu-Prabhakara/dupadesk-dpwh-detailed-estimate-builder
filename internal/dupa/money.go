package dupa

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Money and quantities in this tool are exact integers. Nothing is ever held in
// a binary float, because a bid is a document somebody signs: a peso that
// appears and disappears between the unit price and the extended amount is a
// bid that does not add up, and a bid that does not add up gets a contractor
// asked to explain it in front of a bids and awards committee.
//
//   - Centavos is money in whole centavos. One peso is 100.
//   - Qty is a quantity in thousandths of its stated unit. One cubic metre is
//     1000; 12.5 bags is 12500. Three decimal places is what a bill of
//     quantities carries.
//   - Basis points carry a percentage: 1200 bp is 12 per cent. Two decimal
//     places on the percentage, exactly.
//
// ROUNDING. Every multiplication and division below rounds HALF AWAY FROM ZERO
// to the nearest centavo — the ordinary commercial rounding, where 0.5 goes up
// and -0.5 goes down. There is exactly one rounding function in this tool, it
// is the one below, and it is tested on its boundaries. The tool states this
// in its interface, because the alternative convention (half to even) gives
// different totals on a long bill of quantities.

// Centavos is an amount of money in whole centavos.
type Centavos int64

// Qty is a quantity in thousandths of its unit.
type Qty int64

// QtyScale is the number of thousandths in one whole unit.
const QtyScale = 1000

// BpScale is the number of basis points in a whole, 100 per cent.
const BpScale = 10000

// MaxCentavos caps any amount at one hundred billion pesos. Nothing in an MSME
// contractor's estimate comes near it, and the cap is what keeps every
// multiplication below inside int64 rather than silently wrapping into a
// negative price. An int64 holds about 9.2e18; the largest product this tool
// forms is an amount times a quantity, and the two caps together keep that
// under 1e18.
const MaxCentavos = Centavos(100_000_000_000) * 100

// MaxQty caps a quantity at ten million units. A single pay item on a
// barangay road contract is measured in hundreds or thousands.
const MaxQty = Qty(10_000_000) * QtyScale

// MaxBp caps a markup percentage at 1000 per cent, which is already absurd;
// the point is that a mistyped 120000 cannot become a price.
const MaxBp = 100 * BpScale

var errOverflow = errors.New("that figure is larger than this tool will calculate with")

// roundDiv divides n by d, rounding half away from zero. d must be positive.
// This is the only place in the tool where a remainder is resolved.
func roundDiv(n, d int64) int64 {
	if d <= 0 {
		panic("dupa: roundDiv needs a positive divisor")
	}
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
}

// MulQty multiplies an amount by a quantity: a rate per unit times a number of
// units. Rounds half away from zero to the centavo.
func MulQty(rate Centavos, quantity Qty) (Centavos, error) {
	if err := CheckAmount(rate); err != nil {
		return 0, err
	}
	if err := CheckQty(quantity); err != nil {
		return 0, err
	}
	out := Centavos(roundDiv(int64(rate)*int64(quantity), QtyScale))
	return out, CheckAmount(out)
}

// DivQty divides an amount by a quantity, giving an amount per unit: a total
// cost over the quantity it was worked out for. Rounds half away from zero to
// the centavo. A zero or negative quantity is refused rather than producing an
// infinity or a zero that would read as a free pay item.
func DivQty(total Centavos, quantity Qty) (Centavos, error) {
	if err := CheckAmount(total); err != nil {
		return 0, err
	}
	if quantity <= 0 {
		return 0, fmt.Errorf("a unit price cannot be worked out for a quantity of %s", quantity)
	}
	if err := CheckQty(quantity); err != nil {
		return 0, err
	}
	out := Centavos(roundDiv(int64(total)*QtyScale, int64(quantity)))
	return out, CheckAmount(out)
}

// QtyDiv divides one quantity by another, giving a quantity: a quantity of
// output over an output per hour, giving hours. Rounds half away from zero to
// the thousandth. A zero or negative divisor is refused rather than producing a
// zero that would read as work taking no time at all.
func QtyDiv(quantity, per Qty) (Qty, error) {
	if per <= 0 {
		return 0, fmt.Errorf("cannot divide by a rate of %s", per)
	}
	if err := CheckQty(quantity); err != nil {
		return 0, err
	}
	if err := CheckQty(per); err != nil {
		return 0, err
	}
	out := Qty(roundDiv(int64(quantity)*QtyScale, int64(per)))
	return out, CheckQty(out)
}

// QtyMul multiplies two quantities, giving a quantity: a crew count times a
// number of hours, giving crew-hours. Rounds half away from zero to the
// thousandth.
func QtyMul(a, b Qty) (Qty, error) {
	if err := CheckQty(a); err != nil {
		return 0, err
	}
	if err := CheckQty(b); err != nil {
		return 0, err
	}
	out := Qty(roundDiv(int64(a)*int64(b), QtyScale))
	return out, CheckQty(out)
}

// Pct takes a percentage of an amount, the percentage given in basis points.
// Rounds half away from zero to the centavo.
func Pct(amount Centavos, bp int) (Centavos, error) {
	if err := CheckAmount(amount); err != nil {
		return 0, err
	}
	if bp < 0 {
		return 0, fmt.Errorf("a markup cannot be negative: %s", FormatBp(bp))
	}
	if bp > MaxBp {
		return 0, fmt.Errorf("%s is not a markup this tool will calculate with", FormatBp(bp))
	}
	out := Centavos(roundDiv(int64(amount)*int64(bp), BpScale))
	return out, CheckAmount(out)
}

// MulCount multiplies an amount by a count of things — three labourers on one
// hourly rate. Both the count and the hours it is later divided by are
// quantities, so this is MulQty under another name, kept separate only because
// the two read differently at the call site.
func MulCount(rate Centavos, count Qty) (Centavos, error) { return MulQty(rate, count) }

// CheckAmount refuses an amount outside what the tool will calculate with.
func CheckAmount(amount Centavos) error {
	if amount > MaxCentavos || amount < -MaxCentavos {
		return fmt.Errorf("%w: %s", errOverflow, FormatPeso(amount))
	}
	return nil
}

// CheckQty refuses a quantity outside what the tool will calculate with. It
// allows zero and negatives through: whether a zero quantity is an error is a
// question for the caller that knows what the quantity is for, and it must be
// reported as a named fault rather than swallowed here.
func CheckQty(quantity Qty) error {
	if quantity > MaxQty || quantity < -MaxQty {
		return fmt.Errorf("%w: %s", errOverflow, quantity)
	}
	return nil
}

// ---------- reading and writing the figures ----------

// ParsePeso reads an amount of money written the way a person types it —
// "1,234.56", "₱1234.5", "1234" — into exact centavos. More than two decimal
// places is refused rather than rounded, because a price with three decimals is
// nearly always a typing mistake and the operator should see it.
func ParsePeso(raw string) (Centavos, error) {
	text := strings.TrimSpace(raw)
	text = strings.NewReplacer("₱", "", "P", "", ",", "", " ", "").Replace(text)
	if text == "" {
		return 0, errors.New("that is not an amount")
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, _ := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places; money here is exact to the centavo", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if w > int64(MaxCentavos)/100 {
		return 0, fmt.Errorf("%w: %q", errOverflow, raw)
	}
	out := Centavos(w*100 + f)
	if negative {
		out = -out
	}
	return out, CheckAmount(out)
}

// ParseQty reads a quantity into exact thousandths. More than three decimal
// places is refused for the same reason ParsePeso refuses three.
func ParseQty(raw string) (Qty, error) {
	text := strings.NewReplacer(",", "", " ", "").Replace(strings.TrimSpace(raw))
	if text == "" {
		return 0, errors.New("that is not a quantity")
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, _ := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 3 {
		return 0, fmt.Errorf("%q has more than three decimal places; quantities here are exact to a thousandth", raw)
	}
	for len(frac) < 3 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a quantity", raw)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a quantity", raw)
	}
	if w > int64(MaxQty)/QtyScale {
		return 0, fmt.Errorf("%w: %q", errOverflow, raw)
	}
	out := Qty(w*QtyScale + f)
	if negative {
		out = -out
	}
	return out, CheckQty(out)
}

// ParsePercent reads a percentage into basis points: "12", "12.5", "12.50".
func ParsePercent(raw string) (int, error) {
	text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if text == "" {
		return 0, errors.New("that is not a percentage")
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, _ := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places; a markup here is exact to a hundredth of a per cent", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	out := int(w*100 + f)
	if negative {
		out = -out
	}
	if out > MaxBp || out < -MaxBp {
		return 0, fmt.Errorf("%w: %q", errOverflow, raw)
	}
	return out, nil
}

// FormatPeso writes an amount with a thousands separator and two decimals, the
// way it has to appear on a bid form. No currency sign: the interface and the
// sheets put "PHP" in the column heading once, rather than on every row.
func FormatPeso(amount Centavos) string {
	negative := amount < 0
	if negative {
		amount = -amount
	}
	whole := strconv.FormatInt(int64(amount)/100, 10)
	frac := int64(amount) % 100
	var grouped strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), frac)
}

// String writes a quantity with three decimals and no trailing zero noise:
// 1000 is "1", 1500 is "1.5", 1234 is "1.234".
func (q Qty) String() string {
	negative := q < 0
	if negative {
		q = -q
	}
	text := fmt.Sprintf("%d.%03d", int64(q)/QtyScale, int64(q)%QtyScale)
	text = strings.TrimRight(text, "0")
	text = strings.TrimSuffix(text, ".")
	if negative {
		text = "-" + text
	}
	return text
}

// String writes an amount the way FormatPeso does.
func (c Centavos) String() string { return FormatPeso(c) }

// FormatBp writes basis points as a percentage: 1250 is "12.5%".
func FormatBp(bp int) string {
	negative := bp < 0
	if negative {
		bp = -bp
	}
	text := fmt.Sprintf("%d.%02d", bp/100, bp%100)
	text = strings.TrimRight(text, "0")
	text = strings.TrimSuffix(text, ".")
	if negative {
		text = "-" + text
	}
	return text + "%"
}
