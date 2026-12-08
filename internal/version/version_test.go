package version

import "testing"

func TestDefaultVersion(t *testing.T) {
	if Version == "" {
		t.Fatal("expected Version to be non-empty")
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "plain semver", raw: "2.0.1", want: "2.0.1"},
		{name: "lowercase v prefix", raw: "v2.0.1", want: "2.0.1"},
		{name: "uppercase V prefix", raw: "V2.1.0", want: "2.1.0"},
		{name: "whitespace around tag", raw: "  v2.0.0-rc.1 \n", want: "2.0.0-rc.1"},
		{name: "empty string falls back to dev", raw: "", want: "dev"},
		{name: "only v prefix falls back to dev", raw: "v", want: "dev"},
		{name: "dev stays dev", raw: "dev", want: "dev"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Normalize(tc.raw); got != tc.want {
				t.Errorf("Normalize(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
