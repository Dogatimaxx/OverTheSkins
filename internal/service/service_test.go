package service

import (
	"testing"

	_ "github.com/overtheskins/overtheskins/internal/provider/all"
)

func TestOrder(t *testing.T) {
	s, err := New([]string{"mojang", "elyby", "skmedix", "tlauncher", "drasl", "blessingskin", "littleskin"})
	if err != nil {
		t.Fatal(err)
	}
	o, ok := s.Order("23")
	if !ok || len(o) != 7 || o[0].Name() != "elyby" || o[1].Name() != "tlauncher" || o[2].Name() != "mojang" {
		t.Fatalf("bad order %v %v", o, ok)
	}
	for _, bad := range []string{"11", "9", "a"} {
		if _, ok := s.Order(bad); ok {
			t.Errorf("%q should be invalid", bad)
		}
	}
}
