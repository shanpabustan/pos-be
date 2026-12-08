package pgtype

import (
	"reflect"
	"testing"
)

func TestTextArrayScan(t *testing.T) {
	cases := map[string][]string{
		`{}`:                     {},
		`{a,b}`:                  {"a", "b"},
		`{"a b","c,d"}`:          {"a b", "c,d"},
		`{"say \"hi\"",plain}`:   {`say "hi"`, "plain"},
		`{catalog.view,sales.x}`: {"catalog.view", "sales.x"},
	}
	for in, want := range cases {
		var a TextArray
		if err := a.Scan(in); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if !reflect.DeepEqual([]string(a), want) {
			t.Fatalf("%s: got %#v want %#v", in, a, want)
		}
	}
	var a TextArray
	if err := a.Scan("not-an-array"); err == nil {
		t.Fatal("expected error for invalid literal")
	}
}

func TestTextArrayRoundTrip(t *testing.T) {
	in := TextArray{`x`, `with "quote"`, `back\slash`, `comma,here`}
	v, _ := in.Value()
	var out TextArray
	if err := out.Scan(v); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip: %#v -> %v -> %#v", in, v, out)
	}
}

func TestJSON(t *testing.T) {
	var j JSON
	if err := j.Scan([]byte(`{"a":1}`)); err != nil || string(j) != `{"a":1}` {
		t.Fatal("scan failed")
	}
	if b, _ := JSON(nil).MarshalJSON(); string(b) != "null" {
		t.Fatal("nil JSON must marshal as null")
	}
	if string(JSON(nil).OrEmptyObject()) != "{}" {
		t.Fatal("OrEmptyObject")
	}
}
