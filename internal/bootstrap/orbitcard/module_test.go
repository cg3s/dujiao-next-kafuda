package orbitcard

import (
	"testing"
)

func TestReadCapabilitiesRequireExplicitEnvironment(t *testing.T) {
	t.Setenv("ORBITCARD_ALLOW_READS", "")
	t.Setenv("ORBITCARD_API_KEY", "offline-test-a")
	t.Setenv("ORBITCARD_API_SECRET", "test-only-secret")
	t.Setenv("ORBITCARD_ALLOW_VERIFICATION", "1")
	if live := liveReader(); live.Reader != nil || live.AllowDetails {
		t.Fatal("verification must not enable reads")
	}
	t.Setenv("ORBITCARD_ALLOW_VERIFICATION", "")
	t.Setenv("ORBITCARD_ALLOW_READS", "1")
	first := liveReader()
	if first.Reader == nil || first.AllowDetails || first.Scope == "" || first.Scope == "offline-test-a" {
		t.Fatal("unexpected read capability")
	}
	t.Setenv("ORBITCARD_API_KEY", "offline-test-b")
	t.Setenv("ORBITCARD_ALLOW_VERIFICATION", "1")
	if next := liveReader(); next.Reader == nil || !next.AllowDetails || next.Scope == first.Scope {
		t.Fatal("rotated key inherited original merchant scope")
	}
	t.Setenv("ORBITCARD_API_SECRET", "")
	if live := liveReader(); live.Reader != nil || live.AllowDetails {
		t.Fatal("incomplete configuration enabled merchant calls")
	}
}
