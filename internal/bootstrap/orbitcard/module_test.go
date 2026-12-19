package orbitcard

import "testing"

func TestClientsBindMerchantAndSeparateOperator(t *testing.T) {
	first, err := clients("offline-test-a", "test-only-secret", false)
	if err != nil || first.Reader == nil || first.Operator != nil || first.Scope == "" || first.Scope == "offline-test-a" {
		t.Fatal("unexpected read capability")
	}
	next, err := clients("offline-test-b", "test-only-secret", true)
	if err != nil || next.Reader == nil || next.Operator == nil || next.Scope == first.Scope {
		t.Fatal("rotated key inherited original merchant scope")
	}
	if _, err := clients("offline-test-b", "", true); err == nil {
		t.Fatal("incomplete configuration enabled merchant calls")
	}
}
