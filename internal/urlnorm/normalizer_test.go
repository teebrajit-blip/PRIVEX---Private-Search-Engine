package urlnorm

import (
	"testing"
)

func TestNormalizeConservative(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "HTTPS://EXAMPLE.COM:443/docs/search?b=2&a=1#section",
			expected: "https://example.com/docs/search?a=1&b=2",
		},
		{
			input:    "http://example.com:80/path/to/resource",
			expected: "http://example.com/path/to/resource",
		},
		{
			input:    "https://example.com/page?utm_source=twitter&utm_medium=social&q=golang",
			expected: "https://example.com/page?q=golang",
		},
		{
			input:    "https://example.com/article?fbclid=12345&ref=home",
			expected: "https://example.com/article?ref=home",
		},
	}

	for _, tt := range tests {
		got, err := Normalize(tt.input)
		if err != nil {
			t.Fatalf("Normalize(%q) error: %v", tt.input, err)
		}
		if got != tt.expected {
			t.Errorf("Normalize(%q) = %q; want %q", tt.input, got, tt.expected)
		}
	}
}

func TestSlashPreservation(t *testing.T) {
	// Section 2 Correction #2: /page and /page/ must not be collapsed
	p1, _ := Normalize("https://example.com/page")
	p2, _ := Normalize("https://example.com/page/")

	if p1 == p2 {
		t.Errorf("expected /page and /page/ to remain distinct, but both became %q", p1)
	}
}
