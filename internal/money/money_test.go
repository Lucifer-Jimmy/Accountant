package money

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr error
	}{
		{in: "1234.5", want: 123450},
		{in: "1234.50", want: 123450},
		{in: "0.01", want: 1},
		{in: "0", want: 0},
		{in: " 12 ", want: 1200},
		{in: "+7", want: 700},
		{in: "-3.2", want: -320},
		{in: ".5", want: 50},
		{in: "5.", want: 500},
		{in: "1.230", want: 123},
		{in: "¥1,234.56", want: 123456},
		{in: "1 234.56", want: 123456},
		{in: "￥１，２３４．５６", want: 123456}, // full-width input method
		{in: "12。5", want: 1250},        // Chinese full stop as decimal point
		{in: "－８", want: -800},
		{in: "10000000000000", want: 1_000_000_000_000_000}, // exactly MaxAbsCents

		{in: "", wantErr: ErrEmpty},
		{in: "   ", wantErr: ErrEmpty},
		{in: "¥", wantErr: ErrEmpty},
		{in: "1.234", wantErr: ErrPrecision},
		{in: "0.001", wantErr: ErrPrecision},
		{in: "abc", wantErr: ErrFormat},
		{in: "1e5", wantErr: ErrFormat},
		{in: "1.2.3", wantErr: ErrFormat},
		{in: "-", wantErr: ErrFormat},
		{in: ".", wantErr: ErrFormat},
		{in: "--5", wantErr: ErrFormat},
		{in: "12元", wantErr: ErrFormat},
		{in: "10000000000000.01", wantErr: ErrRange},
		{in: "99999999999999999999999", wantErr: ErrRange},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if tt.wantErr != nil {
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Parse(%q) error = %v, want %v", tt.in, err, tt.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Parse(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		cents int64
		want  string
	}{
		{0, "0.00"},
		{1, "0.01"},
		{10, "0.10"},
		{123450, "1234.50"},
		{-5, "-0.05"},
		{-123456, "-1234.56"},
		{MaxAbsCents, "10000000000000.00"},
	}
	for _, tt := range tests {
		if got := Format(tt.cents); got != tt.want {
			t.Errorf("Format(%d) = %q, want %q", tt.cents, got, tt.want)
		}
	}
}

func TestFormatParseRoundTrip(t *testing.T) {
	for _, cents := range []int64{0, 1, 99, 100, 123456789, -1, -100050, MaxAbsCents, -MaxAbsCents} {
		got, err := Parse(Format(cents))
		if err != nil || got != cents {
			t.Errorf("Parse(Format(%d)) = %d, %v", cents, got, err)
		}
	}
}
