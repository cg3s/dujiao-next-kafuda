package jsonmap

import (
	"reflect"
	"testing"
)

func TestJSONDatabaseRoundTrip(t *testing.T) {
	original := JSON{
		"enabled": true,
		"name":    "storefront",
		"nested":  map[string]interface{}{"count": float64(2)},
	}

	encoded, err := original.Value()
	if err != nil {
		t.Fatalf("encode JSON value: %v", err)
	}

	var decoded JSON
	if err := decoded.Scan(encoded); err != nil {
		t.Fatalf("scan JSON value: %v", err)
	}
	if !reflect.DeepEqual(decoded, original) {
		t.Fatalf("JSON round trip mismatch\nwant: %#v\ngot:  %#v", original, decoded)
	}
}

func TestJSONScanNilCreatesEmptyObject(t *testing.T) {
	value := JSON{"stale": true}
	if err := value.Scan(nil); err != nil {
		t.Fatalf("scan nil JSON: %v", err)
	}
	if value == nil || len(value) != 0 {
		t.Fatalf("scan nil should create an empty object, got %#v", value)
	}
}

func TestJSONNilDatabaseValueStaysNull(t *testing.T) {
	var value JSON
	encoded, err := value.Value()
	if err != nil {
		t.Fatalf("encode nil JSON: %v", err)
	}
	if encoded != nil {
		t.Fatalf("nil JSON should produce a NULL driver value, got %#v", encoded)
	}
}

func TestJSONScanStringFromTextColumn(t *testing.T) {
	var decoded JSON
	raw := `{"title":"示例公司","tax_no":"91110105MA0012345X","email":"finance@example.com","remark":"电子普票"}`
	if err := decoded.Scan(raw); err != nil {
		t.Fatalf("scan string JSON: %v", err)
	}
	want := JSON{
		"title":  "示例公司",
		"tax_no": "91110105MA0012345X",
		"email":  "finance@example.com",
		"remark": "电子普票",
	}
	if !reflect.DeepEqual(decoded, want) {
		t.Fatalf("string JSON scan mismatch\nwant: %#v\ngot:  %#v", want, decoded)
	}

	// Empty or whitespace text column yields empty non-nil object instead of error.
	if err := decoded.Scan("   "); err != nil {
		t.Fatalf("scan whitespace string JSON: %v", err)
	}
	if decoded == nil || len(decoded) != 0 {
		t.Fatalf("whitespace string should yield empty object, got %#v", decoded)
	}
}
