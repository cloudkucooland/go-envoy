package envoy

import (
	"testing"
)

func TestNormalizeHost(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "2607:fb91:4604:89e5:fa33:31ff:fe4e:1004",
			expected: "[2607:fb91:4604:89e5:fa33:31ff:fe4e:1004]",
		},
		{
			input:    "[2607:fb91:4604:89e5:fa33:31ff:fe4e:1004]",
			expected: "[2607:fb91:4604:89e5:fa33:31ff:fe4e:1004]",
		},
		{
			input:    "192.168.1.50",
			expected: "192.168.1.50",
		},
		{
			input:    "envoy.local",
			expected: "envoy.local",
		},
		{
			input:    "[::1]:8443",
			expected: "[::1]:8443",
		},
	}

	for _, test := range tests {
		got := normalizeHost(test.input)
		if got != test.expected {
			t.Errorf("normalizeHost(%q) = %q, expected %q", test.input, got, test.expected)
		}
	}
}

func TestNew_IPv6(t *testing.T) {
	e := New("2607:fb91:4604:89e5:fa33:31ff:fe4e:1004", "my-token")
	expectedHost := "[2607:fb91:4604:89e5:fa33:31ff:fe4e:1004]"
	if e.host != expectedHost {
		t.Errorf("New with IPv6 host resulted in e.host = %q, expected %q", e.host, expectedHost)
	}
}
