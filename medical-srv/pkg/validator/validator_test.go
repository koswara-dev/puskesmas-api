package validator

import (
	"errors"
	"testing"
)

func TestValidateNIK(t *testing.T) {
	tests := []struct {
		name    string
		nik     string
		wantErr error
	}{
		{name: "valid 16 digits", nik: "3201010101900001", wantErr: nil},
		{name: "too short", nik: "12345", wantErr: ErrInvalidNIK},
		{name: "contains letter", nik: "320101010190000A", wantErr: ErrInvalidNIK},
		{name: "empty", nik: "", wantErr: ErrInvalidNIK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateNIK(tc.nik)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateNIK(%q) error = %v, want %v", tc.nik, err, tc.wantErr)
			}
		})
	}
}

func TestValidateBPJSNumber(t *testing.T) {
	tests := []struct {
		name    string
		noBPJS  string
		wantErr error
	}{
		{name: "valid 13 digits", noBPJS: "0001234567890", wantErr: nil},
		{name: "too short", noBPJS: "00012345", wantErr: ErrInvalidBPJS},
		{name: "too long", noBPJS: "00012345678901", wantErr: ErrInvalidBPJS},
		{name: "contains letter", noBPJS: "000123456789A", wantErr: ErrInvalidBPJS},
		{name: "empty", noBPJS: "", wantErr: ErrInvalidBPJS},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateBPJSNumber(tc.noBPJS)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateBPJSNumber(%q) error = %v, want %v", tc.noBPJS, err, tc.wantErr)
			}
		})
	}
}

func TestValidateGender(t *testing.T) {
	tests := []struct {
		name    string
		gender  string
		wantErr error
	}{
		{name: "valid L", gender: "L", wantErr: nil},
		{name: "valid P", gender: "P", wantErr: nil},
		{name: "lowercase l", gender: "l", wantErr: ErrInvalidGender},
		{name: "invalid X", gender: "X", wantErr: ErrInvalidGender},
		{name: "empty", gender: "", wantErr: ErrInvalidGender},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateGender(tc.gender)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateGender(%q) error = %v, want %v", tc.gender, err, tc.wantErr)
			}
		})
	}
}

func TestMaskBPJSNumber(t *testing.T) {
	got := MaskBPJSNumber("0001234567890")
	want := "*********7890"
	if got != want {
		t.Fatalf("MaskBPJSNumber() = %q, want %q", got, want)
	}
}

func TestParsePagination(t *testing.T) {
	tests := []struct {
		name      string
		pageStr   string
		limitStr  string
		wantPage  int
		wantLimit int
		wantErr   bool
	}{
		{name: "defaults", pageStr: "", limitStr: "", wantPage: 1, wantLimit: 10, wantErr: false},
		{name: "valid custom", pageStr: "2", limitStr: "50", wantPage: 2, wantLimit: 50, wantErr: false},
		{name: "max limit boundary", pageStr: "1", limitStr: "100", wantPage: 1, wantLimit: 100, wantErr: false},
		{name: "page zero", pageStr: "0", limitStr: "10", wantErr: true},
		{name: "page negative", pageStr: "-2", limitStr: "10", wantErr: true},
		{name: "page non-numeric", pageStr: "abc", limitStr: "10", wantErr: true},
		{name: "limit zero", pageStr: "1", limitStr: "0", wantErr: true},
		{name: "limit negative", pageStr: "1", limitStr: "-10", wantErr: true},
		{name: "limit exceeds max", pageStr: "1", limitStr: "500", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, limit, err := ParsePagination(tc.pageStr, tc.limitStr)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParsePagination(%q, %q) error = %v, wantErr %v", tc.pageStr, tc.limitStr, err, tc.wantErr)
			}
			if !tc.wantErr && (page != tc.wantPage || limit != tc.wantLimit) {
				t.Fatalf("ParsePagination(%q, %q) = (%d, %d), want (%d, %d)", tc.pageStr, tc.limitStr, page, limit, tc.wantPage, tc.wantLimit)
			}
		})
	}
}
