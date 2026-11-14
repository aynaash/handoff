package cmd

import "testing"

func TestIsNewerVersion(t *testing.T) {
	tests := []struct {
		current string
		latest  string
		want    bool
	}{
		{"v0.1.0", "v0.2.0", true},
		{"v0.2.0", "v0.3.0", true},
		{"v0.3.0", "v0.3.0", false},
		{"v0.3.0", "v0.2.0", false},
		{"v0.3.0", "v1.0.0", true},
		{"v1.0.0", "v0.9.9", false},
		{"v0.3.1", "v0.3.2", true},
		{"v0.3.2", "v0.3.1", false},
		{"v0.4.0-dev", "v0.4.0", false},
	}

	for _, tt := range tests {
		got := isNewerVersion(tt.current, tt.latest)
		if got != tt.want {
			t.Errorf("isNewerVersion(%q, %q) = %v; want %v", tt.current, tt.latest, got, tt.want)
		}
	}
}
