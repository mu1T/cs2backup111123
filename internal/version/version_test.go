package version

import "testing"

func TestDefaultVersion(t *testing.T) {
	if Version == "" {
		t.Fatal("expected Version to be non-empty")
	}
}
