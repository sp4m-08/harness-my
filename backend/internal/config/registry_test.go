package config

import "testing"

func TestRegistryHasFreeAndPaidModels(t *testing.T) {
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	freeCount := 0
	paidCount := 0
	for _, m := range reg.Models {
		switch m.Tier {
		case "free":
			freeCount++
		case "paid":
			paidCount++
		default:
			t.Fatalf("model %s has invalid tier %q", m.ID, m.Tier)
		}
	}
	if freeCount == 0 || paidCount == 0 {
		t.Fatalf("expected both free and paid models, got free=%d paid=%d", freeCount, paidCount)
	}
}
