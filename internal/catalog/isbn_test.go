package catalog

import "testing"

func TestISBNMatchKey(t *testing.T) {
	tests := []struct{ input, want string }{
		{"0-306-40615-2", "0306406152"},
		{"0-8044-2957-x", "080442957X"},
		{" 978 0306 406157 ", "9780306406157"},
		{"abc", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := ISBNMatchKey(tt.input); got != tt.want {
			t.Errorf("ISBNMatchKey(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestNormalizeISBN(t *testing.T) {
	tests := []struct{ input, want string }{
		{"9780306406157", "9780306406157"},
		{"978-0-306-40615-7", "9780306406157"},
		{"0-306-40615-2", "0306406152"},
		{"080442957x", "080442957X"},
		{"", ""},
		{"012345678905", ""},
		{"08044X2957", ""},
		{"978030640615X", ""},
		{"abc", ""},
		{"٩٧٨٠٣٠٦٤٠٦١٥٧", ""},
	}
	for _, tt := range tests {
		if got := NormalizeISBN(tt.input); got != tt.want {
			t.Errorf("NormalizeISBN(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
