package utils

import (
	"testing"
)

func TestValidLuhn(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"Valid luhn number", "79927398713", true},
		{"Invalid luhn number", "79927398714", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidLuhn(tt.value); got != tt.want {
				t.Errorf("ValidLuhn() = %v, want %v", got, tt.want)
			}
		})
	}
}
