package records

import (
	"fmt"
	"strings"
	"time"
)

// Dates are held as ISO yyyy-mm-dd strings and printed with the month in words,
// "15 August 2010", because 01/02/2010 is the first of February in Mumbai and
// the second of January on half the printers in Manila.

// ParseDate reads yyyy-mm-dd. An empty string is allowed and returns "".
func ParseDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return "", fmt.Errorf("%q is not a date written yyyy-mm-dd", raw)
	}
	if t.Year() < 1900 || t.Year() > 2200 {
		return "", fmt.Errorf("%q is outside the years this tool accepts", raw)
	}
	return t.Format("2006-01-02"), nil
}

// LongDate prints an ISO date as "15 August 2010". A blank date prints blank.
func LongDate(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return ""
	}
	return t.Format("2 January 2006")
}

var ordinals = []string{"", "First", "Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth", "Ninth", "Tenth",
	"Eleventh", "Twelfth", "Thirteenth", "Fourteenth", "Fifteenth", "Sixteenth", "Seventeenth", "Eighteenth", "Nineteenth",
	"Twentieth", "Twenty-first", "Twenty-second", "Twenty-third", "Twenty-fourth", "Twenty-fifth", "Twenty-sixth",
	"Twenty-seventh", "Twenty-eighth", "Twenty-ninth", "Thirtieth", "Thirty-first"}

var ones = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve",
	"Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}
var tens = []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}

// under100 spells 1..99; 0 spells as "".
func under100(n int) string {
	if n < 20 {
		return ones[n]
	}
	if n%10 == 0 {
		return tens[n/10]
	}
	return tens[n/10] + "-" + strings.ToLower(ones[n%10])
}

// yearWords spells a year the way a certificate writes it out in full:
// 1998 "One Thousand Nine Hundred Ninety-eight", 2010 "Two Thousand Ten".
func yearWords(y int) string {
	var parts []string
	if th := y / 1000; th > 0 {
		parts = append(parts, ones[th]+" Thousand")
	}
	if h := (y / 100) % 10; h > 0 {
		parts = append(parts, ones[h]+" Hundred")
	}
	if r := y % 100; r > 0 {
		parts = append(parts, under100(r))
	}
	return strings.Join(parts, " ")
}

// DateInWords spells an ISO date, as a transfer certificate prints the date of
// birth a second time: "Fifteenth August Two Thousand Ten". It is derived from
// the same date as the figures, so the two can never disagree.
func DateInWords(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return ""
	}
	return ordinals[t.Day()] + " " + t.Month().String() + " " + yearWords(t.Year())
}

// AgeOn is the completed years between birth and on, both ISO. It returns -1
// when either date is missing or birth is after on.
func AgeOn(birth, on string) int {
	b, err1 := time.Parse("2006-01-02", birth)
	o, err2 := time.Parse("2006-01-02", on)
	if err1 != nil || err2 != nil || o.Before(b) {
		return -1
	}
	age := o.Year() - b.Year()
	if o.Month() < b.Month() || (o.Month() == b.Month() && o.Day() < b.Day()) {
		age--
	}
	return age
}
