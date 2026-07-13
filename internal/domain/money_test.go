package domain

import "testing"

func TestParseFormatMoneyAndQuantity(t *testing.T) {
	m, err := ParseMoney("100.50")
	if err != nil || m.String() != "100.5000" {
		t.Fatalf("money = %q %v", m.String(), err)
	}
	q, err := ParseQuantity("2.5")
	if err != nil || q.String() != "2.500" {
		t.Fatalf("qty = %q %v", q.String(), err)
	}
}

func TestMulQuantityNotional(t *testing.T) {
	px, _ := ParseMoney("100.00")
	qty, _ := ParseQuantity("2.5")
	n, err := px.MulQuantity(qty)
	if err != nil || n.String() != "250.0000" {
		t.Fatalf("notional = %q %v", n.String(), err)
	}
}

func TestNegAndSigns(t *testing.T) {
	m, _ := ParseMoney("10.00")
	if m.Neg().String() != "-10.0000" || !m.Neg().IsNegative() {
		t.Fatal("Neg/IsNegative")
	}
	q, _ := ParseQuantity("3")
	if q.Neg().String() != "-3.000" || !q.IsPositive() {
		t.Fatal("qty signs")
	}
}

func TestParseInvalid(t *testing.T) {
	if _, err := ParseMoney("abc"); err == nil {
		t.Fatal("expected money parse error")
	}
	if _, err := ParseQuantity("1.2345"); err == nil {
		t.Fatal("expected quantity precision error")
	}
}
