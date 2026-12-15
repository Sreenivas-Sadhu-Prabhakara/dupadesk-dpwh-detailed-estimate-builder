package dupa

import "testing"

// The rounding mode is half away from zero, and these are its boundaries. If
// this table changes, every total in every sheet the tool has ever produced
// changes with it.
func TestRoundDivHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		n, d, want int64
	}{
		{0, 10, 0},
		{4, 10, 0},
		{5, 10, 1},  // exactly a half goes up
		{14, 10, 1}, // 1.4 down
		{15, 10, 2}, // 1.5 up
		{25, 10, 3}, // 2.5 up, NOT to even
		{-5, 10, -1},
		{-15, 10, -2},
		{-4, 10, 0},
		{7, 1, 7},
	}
	for _, c := range cases {
		if got := roundDiv(c.n, c.d); got != c.want {
			t.Errorf("roundDiv(%d, %d) = %d, want %d", c.n, c.d, got, c.want)
		}
	}
}

func TestRoundDivRefusesZeroDivisor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("roundDiv(1, 0) returned instead of panicking; a silent zero here becomes a free pay item")
		}
	}()
	_ = roundDiv(1, 0)
}

func TestMulQty(t *testing.T) {
	cases := []struct {
		name string
		rate Centavos
		qty  Qty
		want Centavos
	}{
		{"whole units", 12345, 3 * QtyScale, 37035},
		{"a fraction of a unit", 10000, 1500, 15000},
		{"rounds half up", 333, 1500, 500}, // 3.33 x 1.5 = 4.995 -> 5.00
		{"a thousandth", 100000, 1, 100},
		{"nothing of something", 500000, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := MulQty(c.rate, c.qty)
			if err != nil {
				t.Fatalf("MulQty: %v", err)
			}
			if got != c.want {
				t.Errorf("MulQty(%d, %d) = %d, want %d", c.rate, c.qty, got, c.want)
			}
		})
	}
}

func TestDivQtyRefusesZeroAndNegative(t *testing.T) {
	for _, quantity := range []Qty{0, -1, -5000} {
		if _, err := DivQty(100000, quantity); err == nil {
			t.Errorf("DivQty with a quantity of %s returned a price; it must refuse, because the alternative is a unit price of nought", quantity)
		}
	}
}

func TestDivQty(t *testing.T) {
	// PHP 1,000.00 over 3 units is 333.333..., which rounds to 333.33.
	got, err := DivQty(100000, 3*QtyScale)
	if err != nil {
		t.Fatalf("DivQty: %v", err)
	}
	if got != 33333 {
		t.Errorf("DivQty(100000, 3) = %d, want 33333", got)
	}
	// And the half case rounds up: PHP 1.00 over 8 units is 0.125 -> 0.13.
	got, err = DivQty(100, 8*QtyScale)
	if err != nil {
		t.Fatalf("DivQty: %v", err)
	}
	if got != 13 {
		t.Errorf("DivQty(100, 8) = %d, want 13", got)
	}
}

func TestQtyDivAndMul(t *testing.T) {
	// 100 cu.m at 8 cu.m an hour is 12.5 hours.
	hours, err := QtyDiv(100*QtyScale, 8*QtyScale)
	if err != nil {
		t.Fatalf("QtyDiv: %v", err)
	}
	if hours != 12500 {
		t.Errorf("QtyDiv(100, 8) = %s, want 12.5", hours)
	}
	// Three labourers for 12.5 hours is 37.5 crew-hours.
	crew, err := QtyMul(3*QtyScale, hours)
	if err != nil {
		t.Fatalf("QtyMul: %v", err)
	}
	if crew != 37500 {
		t.Errorf("QtyMul(3, 12.5) = %s, want 37.5", crew)
	}
	if _, err := QtyDiv(1000, 0); err == nil {
		t.Error("QtyDiv by a zero output per hour returned a figure; it must refuse")
	}
}

func TestPct(t *testing.T) {
	cases := []struct {
		name   string
		amount Centavos
		bp     int
		want   Centavos
	}{
		{"twelve per cent", 100000, 1200, 12000},
		{"eight per cent of an odd amount", 123457, 800, 9877}, // 9876.56 -> 9876.56? see below
		{"nothing", 100000, 0, 0},
		{"a hundred per cent", 54321, BpScale, 54321},
		{"a quarter of a per cent", 100000, 25, 250},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Pct(c.amount, c.bp)
			if err != nil {
				t.Fatalf("Pct: %v", err)
			}
			if got != c.want {
				t.Errorf("Pct(%d, %d) = %d, want %d", c.amount, c.bp, got, c.want)
			}
		})
	}
	if _, err := Pct(100000, -1); err == nil {
		t.Error("Pct accepted a negative markup")
	}
}

func TestParsePeso(t *testing.T) {
	cases := []struct {
		raw  string
		want Centavos
		bad  bool
	}{
		{raw: "1234.56", want: 123456},
		{raw: "1,234.56", want: 123456},
		{raw: "₱1,234.56", want: 123456},
		{raw: "1234", want: 123400},
		{raw: "1234.5", want: 123450},
		{raw: "0.07", want: 7},
		{raw: ".07", want: 7},
		{raw: "-5.00", want: -500},
		{raw: "1234.567", bad: true}, // refused, not rounded
		{raw: "", bad: true},
		{raw: "abc", bad: true},
		{raw: "1.2.3", bad: true},
	}
	for _, c := range cases {
		got, err := ParsePeso(c.raw)
		if c.bad {
			if err == nil {
				t.Errorf("ParsePeso(%q) = %d, want an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParsePeso(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePeso(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestParseQty(t *testing.T) {
	cases := []struct {
		raw  string
		want Qty
		bad  bool
	}{
		{raw: "100", want: 100000},
		{raw: "12.5", want: 12500},
		{raw: "0.125", want: 125},
		{raw: "1,250.75", want: 1250750},
		{raw: "-3", want: -3000},
		{raw: "1.2345", bad: true},
		{raw: "", bad: true},
		{raw: "x", bad: true},
	}
	for _, c := range cases {
		got, err := ParseQty(c.raw)
		if c.bad {
			if err == nil {
				t.Errorf("ParseQty(%q) = %s, want an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseQty(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseQty(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestParsePercent(t *testing.T) {
	cases := []struct {
		raw  string
		want int
		bad  bool
	}{
		{raw: "12", want: 1200},
		{raw: "12.5", want: 1250},
		{raw: "12.50%", want: 1250},
		{raw: "0", want: 0},
		{raw: "8.125", bad: true},
		{raw: "", bad: true},
	}
	for _, c := range cases {
		got, err := ParsePercent(c.raw)
		if c.bad {
			if err == nil {
				t.Errorf("ParsePercent(%q) = %d, want an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParsePercent(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePercent(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestFormatting(t *testing.T) {
	cases := []struct {
		amount Centavos
		want   string
	}{
		{0, "0.00"},
		{7, "0.07"},
		{123456, "1,234.56"},
		{100000000, "1,000,000.00"},
		{-123456, "-1,234.56"},
		{99, "0.99"},
	}
	for _, c := range cases {
		if got := FormatPeso(c.amount); got != c.want {
			t.Errorf("FormatPeso(%d) = %q, want %q", c.amount, got, c.want)
		}
	}
	for _, c := range []struct {
		q    Qty
		want string
	}{{1000, "1"}, {1500, "1.5"}, {1234, "1.234"}, {0, "0"}, {-2500, "-2.5"}, {12, "0.012"}} {
		if got := c.q.String(); got != c.want {
			t.Errorf("Qty(%d).String() = %q, want %q", c.q, got, c.want)
		}
	}
	for _, c := range []struct {
		bp   int
		want string
	}{{1200, "12%"}, {1250, "12.5%"}, {25, "0.25%"}, {0, "0%"}} {
		if got := FormatBp(c.bp); got != c.want {
			t.Errorf("FormatBp(%d) = %q, want %q", c.bp, got, c.want)
		}
	}
}

// Round-tripping is the property that matters for a figure typed in, printed
// out, and typed in again off the printout.
func TestPesoRoundTrip(t *testing.T) {
	for _, amount := range []Centavos{0, 1, 99, 100, 123456, 100000000, -4567} {
		back, err := ParsePeso(FormatPeso(amount))
		if err != nil {
			t.Fatalf("ParsePeso(FormatPeso(%d)): %v", amount, err)
		}
		if back != amount {
			t.Errorf("round trip of %d gave %d", amount, back)
		}
	}
}

func TestCapsRefuseAbsurdFigures(t *testing.T) {
	if err := CheckAmount(MaxCentavos + 1); err == nil {
		t.Error("CheckAmount accepted an amount above the cap")
	}
	if err := CheckQty(MaxQty + 1); err == nil {
		t.Error("CheckQty accepted a quantity above the cap")
	}
	if _, err := MulQty(MaxCentavos, MaxQty); err == nil {
		t.Error("MulQty of two capped figures returned a product; it must refuse rather than wrap into a negative price")
	}
}
