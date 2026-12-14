package ring

import (
	"reflect"
	"testing"
)

func TestRing_Push_WrapsOldestFirst(t *testing.T) {
	r := New[int](3)
	for i := 1; i <= 5; i++ {
		r.Push(i)
	}
	if got := r.Slice(); !reflect.DeepEqual(got, []int{3, 4, 5}) {
		t.Errorf("got %v", got)
	}
	if last, _ := r.Last(); last != 5 {
		t.Errorf("last %d", last)
	}
}

func TestRing_Slice_PartiallyFilled(t *testing.T) {
	r := New[string](4)
	r.Push("a")
	r.Push("b")
	if got := r.Slice(); !reflect.DeepEqual(got, []string{"a", "b"}) || r.Len() != 2 {
		t.Errorf("got %v", got)
	}
}

func TestRing_Last_Empty(t *testing.T) {
	if _, ok := New[int](2).Last(); ok {
		t.Error("empty ring has no last")
	}
}
