package env

import (
	"slices"
	"testing"
	"time"
)

func TestEnv(t *testing.T) {
	t.Setenv("S", "x")
	t.Setenv("EMPTY", "")
	t.Setenv("L", " a, ,b ")
	t.Setenv("B1", "Yes")
	t.Setenv("B0", "nope")
	t.Setenv("D", "3s")
	t.Setenv("F", "2.5")
	if String("S", "d") != "x" || String("EMPTY", "d") != "d" || String("NONE_SUCH", "d") != "d" {
		t.Fatal("String")
	}
	if !slices.Equal(List("L", ""), []string{"a", "b"}) || List("NONE_SUCH", "") != nil {
		t.Fatal("List")
	}
	if !Bool("B1", false) || Bool("B0", true) || !Bool("NONE_SUCH", true) {
		t.Fatal("Bool")
	}
	if Duration("D", 0) != 3*time.Second || Duration("S", time.Minute) != time.Minute {
		t.Fatal("Duration")
	}
	if Float("F", 0) != 2.5 || Float("S", 1) != 1 {
		t.Fatal("Float")
	}
}
