package collect

import (
	"reflect"
	"testing"
)

func TestReadListeners_OnlyListenState(t *testing.T) {
	ls, err := ReadListeners(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 3 {
		t.Fatalf("got %+v", ls)
	}
	if ls[0].Port != 80 || ls[1].Port != 3000 || ls[2].Proto != "tcp" {
		t.Errorf("got %+v", ls)
	}
}

func TestPortsFor_DedupesAndSorts(t *testing.T) {
	got := portsFor([]uint64{1, 2, 3, 9}, map[uint64]uint16{1: 443, 2: 80, 3: 80})
	if !reflect.DeepEqual(got, []uint16{80, 443}) {
		t.Errorf("got %v", got)
	}
}
