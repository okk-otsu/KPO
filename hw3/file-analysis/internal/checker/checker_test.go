package checker

import "testing"

func TestCheck(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"nil", nil, false},
		{"empty", []byte{}, false},
		{"one byte", []byte{0}, true},
		{"text", []byte("hello"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, details := Check(tt.data)
			if ok != tt.ok {
				t.Fatalf("got %v, want %v: %v", ok, tt.ok, details)
			}
		})
	}
}
