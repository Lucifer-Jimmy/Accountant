//go:build !production

package app

import (
	"reflect"
	"testing"
)

func TestDebugBrowserArgs(t *testing.T) {
	tests := []struct {
		env  string
		want []string
	}{
		{"", nil},
		{"abc", nil},
		{"0", nil},
		{"70000", nil},
		{"9333", []string{"--remote-debugging-port=9333"}},
	}
	for _, tt := range tests {
		t.Setenv("ACCOUNTANT_DEBUG_PORT", tt.env)
		if got := debugBrowserArgs(); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ACCOUNTANT_DEBUG_PORT=%q: got %v, want %v", tt.env, got, tt.want)
		}
	}
}
