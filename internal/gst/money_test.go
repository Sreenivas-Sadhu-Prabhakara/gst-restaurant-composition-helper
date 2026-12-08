package gst

import "testing"

func TestParseRupees(t *testing.T) {
	good := map[string]Paise{
		"₹1,23,456.5": 12345650, "Rs. 99": 9900, "2500.05": 250005, "": 0, " 0.5 ": 50, "INR 1,00,000": 10000000,
	}
	for in, want := range good {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"12.345", "-5", "abc", "1.2.3", "5.", "1e5", "9999999999999"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("ParseRupees(%q) should fail", bad)
		}
	}
}

func TestStringIndianGrouping(t *testing.T) {
	cases := map[Paise]string{
		0: "₹0.00", 5: "₹0.05", 99900: "₹999.00", 100000: "₹1,000.00",
		12345678900: "₹12,34,56,789.00", -150: "-₹1.50",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", in, got, want)
		}
	}
	if got := Paise(123456).Plain(); got != "1234.56" {
		t.Errorf("Plain = %q", got)
	}
}

func TestTaxArithmetic(t *testing.T) {
	if got := TaxAt(Rupees(1000), 250); got != 2500 {
		t.Errorf("2.5%% of ₹1000 = %d paise, want 2500", got)
	}
	if got := TaxAt(10010, 250); got != 250 { // 250.25 paise rounds down
		t.Errorf("2.5%% of ₹100.10 = %d", got)
	}
	if got := TaxAt(10020, 250); got != 251 { // 250.5 rounds half up
		t.Errorf("2.5%% of ₹100.20 = %d", got)
	}
	taxable, tax := BackOut(Rupees(105), 500)
	if taxable != Rupees(100) || tax != Rupees(5) {
		t.Errorf("BackOut ₹105 at 5%% = %d + %d", taxable, tax)
	}
	for gross := Paise(1); gross < 5000; gross += 7 {
		v, x := BackOut(gross, 1800)
		if v+x != gross || x < 0 {
			t.Fatalf("BackOut(%d) parts %d + %d do not add back", gross, v, x)
		}
	}
	if c, s := Halves(101); c != 51 || s != 50 {
		t.Errorf("Halves(101) = %d, %d", c, s)
	}
	// near the top of the range nothing overflows
	if got := TaxAt(MaxEntry*1000, 1800); got != MaxEntry*180 {
		t.Errorf("large TaxAt = %d", got)
	}
}
