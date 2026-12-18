package validator

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	// DefaultPage is the default pagination page number.
	DefaultPage = 1
	// DefaultPageLimit is the default number of items per page.
	DefaultPageLimit = 10
	// MaxPageLimit caps page size to prevent unrestricted resource consumption (OWASP API4:2023).
	MaxPageLimit = 100
)

var (
	// ErrInvalidNIK indicates a NIK that is not exactly 16 numeric digits.
	ErrInvalidNIK = errors.New("NIK harus terdiri dari tepat 16 digit angka")
	// ErrInvalidBPJS indicates a BPJS number that is not exactly 13 numeric digits.
	ErrInvalidBPJS = errors.New("nomor BPJS harus terdiri dari tepat 13 digit angka")
	// ErrInvalidGender indicates a gender value other than "L" or "P".
	ErrInvalidGender = errors.New("gender harus bernilai 'L' atau 'P'")
)

var (
	nikRegex  = regexp.MustCompile(`^[0-9]{16}$`)
	bpjsRegex = regexp.MustCompile(`^[0-9]{13}$`)
)

// ValidateNIK checks that nik consists of exactly 16 numeric digits.
func ValidateNIK(nik string) error {
	if !nikRegex.MatchString(nik) {
		return ErrInvalidNIK
	}
	return nil
}

// ValidateBPJSNumber checks that noBPJS consists of exactly 13 numeric digits.
func ValidateBPJSNumber(noBPJS string) error {
	if !bpjsRegex.MatchString(noBPJS) {
		return ErrInvalidBPJS
	}
	return nil
}

// ValidateGender checks that gender is either "L" or "P".
func ValidateGender(gender string) error {
	if gender != "L" && gender != "P" {
		return ErrInvalidGender
	}
	return nil
}

// MaskBPJSNumber masks all but the last 4 digits of a 13-digit BPJS number.
func MaskBPJSNumber(noBPJS string) string {
	if len(noBPJS) <= 4 {
		return strings.Repeat("*", len(noBPJS))
	}
	return strings.Repeat("*", len(noBPJS)-4) + noBPJS[len(noBPJS)-4:]
}

// MaskNIK masks the middle digits of a 16-digit NIK to protect PII in list responses.
func MaskNIK(nik string) string {
	if len(nik) != 16 {
		return "****************"
	}
	return nik[:4] + "********" + nik[12:]
}

// ParsePagination validates and parses page and limit query strings.
func ParsePagination(pageStr, limitStr string) (int, int, error) {
	page := DefaultPage
	limit := DefaultPageLimit

	if pageStr != "" {
		p, err := strconv.Atoi(pageStr)
		if err != nil || p < 1 {
			return 0, 0, errors.New("parameter page harus bilangan bulat >= 1")
		}
		page = p
	}

	if limitStr != "" {
		l, err := strconv.Atoi(limitStr)
		if err != nil || l < 1 || l > MaxPageLimit {
			return 0, 0, fmt.Errorf("parameter limit harus antara 1 sampai %d", MaxPageLimit)
		}
		limit = l
	}

	return page, limit, nil
}
