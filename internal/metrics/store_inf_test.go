package metrics

import (
	"math"
	"testing"
	"time"
)

func TestStoreRejectsInf(t *testing.T) {
	store := newTestStoreT(t)
	err := store.Write(time.Now(), "test", "bad_metric", math.Inf(1), nil)
	if err == nil {
		t.Fatal("expected error writing +Inf, got nil")
	}
}

func TestStoreRejectsNegInf(t *testing.T) {
	store := newTestStoreT(t)
	err := store.Write(time.Now(), "test", "bad_metric", math.Inf(-1), nil)
	if err == nil {
		t.Fatal("expected error writing -Inf, got nil")
	}
}

func TestStoreRejectsNaN(t *testing.T) {
	store := newTestStoreT(t)
	err := store.Write(time.Now(), "test", "bad_metric", math.NaN(), nil)
	if err == nil {
		t.Fatal("expected error writing NaN, got nil")
	}
}

func TestStoreAcceptsFiniteValues(t *testing.T) {
	store := newTestStoreT(t)
	for _, v := range []float64{0, -1, 1, 3.14, -273.15, 1e18, math.MaxFloat64, math.SmallestNonzeroFloat64} {
		if err := store.Write(time.Now(), "test", "good_metric", v, nil); err != nil {
			t.Fatalf("expected no error writing %v, got: %v", v, err)
		}
	}
}
