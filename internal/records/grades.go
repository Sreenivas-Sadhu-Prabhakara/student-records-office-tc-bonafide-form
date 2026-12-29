package records

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Scheme is how a school year is divided into grading periods.
//
// The school enters every period grade and every final grade itself. This tool
// never averages, weights, transmutes or rounds a grade: the 2026-2027 DepEd
// changes use different weights for different grades and subjects, and a
// recomputed final that disagrees with the class record by one point is worse
// than no computation at all.
type Scheme string

const (
	Quarters  Scheme = "quarters"  // four quarters, the Philippine year up to 2025-2026
	Terms     Scheme = "terms"     // three terms, the Philippine year from 2026-2027
	Semesters Scheme = "semesters" // senior high: each subject belongs to semester 1 or 2
	TwoTerms  Scheme = "two-terms" // a common Indian split; any school may use it
)

// Schemes lists every scheme with its label, for the interface.
func Schemes() []SchemeInfo {
	return []SchemeInfo{
		{Quarters, "Four quarters", PeriodLabels(Quarters)},
		{Terms, "Three terms", PeriodLabels(Terms)},
		{Semesters, "Semesters (senior high): two periods in each semester", PeriodLabels(Semesters)},
		{TwoTerms, "Two terms", PeriodLabels(TwoTerms)},
	}
}

// SchemeInfo describes a scheme.
type SchemeInfo struct {
	Code    Scheme   `json:"code"`
	Label   string   `json:"label"`
	Periods []string `json:"periods"`
}

// PeriodLabels are the column heads of a scheme, or nil for an unknown one.
func PeriodLabels(s Scheme) []string {
	switch s {
	case Quarters:
		return []string{"Q1", "Q2", "Q3", "Q4"}
	case Terms:
		return []string{"Term 1", "Term 2", "Term 3"}
	case Semesters:
		// shortcut: the 2026-2027 semester template for the strengthened senior
		// high school could not be read; two neutral periods per semester is this
		// tool's own working layout until it can be.
		return []string{"Period 1", "Period 2"}
	case TwoTerms:
		return []string{"Term 1", "Term 2"}
	}
	return nil
}

var yearPattern = regexp.MustCompile(`^(\d{4})-(\d{4})$`)

// ParseSchoolYear reads "2026-2027" and returns the starting year. The two
// years must be consecutive, so "2026-2028" and "2026-26" are refused.
func ParseSchoolYear(raw string) (string, int, error) {
	raw = strings.TrimSpace(raw)
	m := yearPattern.FindStringSubmatch(raw)
	if m == nil {
		return "", 0, fmt.Errorf("school year %q must be written like 2026-2027", raw)
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	if b != a+1 || a < 1950 || a > 2200 {
		return "", 0, fmt.Errorf("school year %q: the second year must follow the first", raw)
	}
	return raw, a, nil
}

var levelNumber = regexp.MustCompile(`(\d{1,2})`)

// LevelNumber pulls the grade or class number out of "Grade 11", "Class 8" or
// "11". It returns 0 when there is none, as for "Kindergarten".
func LevelNumber(level string) int {
	m := levelNumber.FindString(level)
	n, _ := strconv.Atoi(m)
	return n
}

// Suggestion is the layout this tool expects for a Philippine school year,
// with the reason, so a mismatch can be shown beside the record rather than
// silently corrected.
type Suggestion struct {
	Scheme      Scheme `json:"scheme"`
	Descriptive bool   `json:"descriptive"`
	Why         string `json:"why"`
}

// Suggest is the expected scheme for a Philippine record. It returns ok=false
// for India, where the board and the school decide.
func Suggest(country, schoolYear, level string) (Suggestion, bool) {
	if country != PH {
		return Suggestion{}, false
	}
	_, start, err := ParseSchoolYear(schoolYear)
	if err != nil {
		return Suggestion{}, false
	}
	n := LevelNumber(level)
	switch {
	case n == 11 || n == 12:
		return Suggestion{Semesters, false, "senior high school is graded by semester"}, true
	case start >= 2026 && n == 1:
		return Suggestion{Terms, true, "from 2026-2027 Grade 1 uses a descriptive, competency-based card (DepEd Orders 009 and 015 s. 2026, as reported)"}, true
	case start >= 2026:
		return Suggestion{Terms, false, "from 2026-2027 the year has three terms (DepEd Orders 009 and 015 s. 2026, as reported)"}, true
	default:
		return Suggestion{Quarters, false, "school years up to 2025-2026 had four quarters"}, true
	}
}

var gradePattern = regexp.MustCompile(`^\d{1,3}(\.\d{1,2})?$`)

// ParseGrade checks a number grade as the school typed it and returns it
// trimmed. Blank is allowed (not yet graded) and stays blank — it is never read
// as zero. A comma is refused outright: "85,5" is not a grade this tool will
// guess at, because it could be 85.5 or a slip for 85.
func ParseGrade(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, ",") {
		return "", fmt.Errorf("grade %q has a comma: write a decimal point, as in 85.5", raw)
	}
	if !gradePattern.MatchString(s) {
		return "", fmt.Errorf("grade %q is not a number like 85 or 85.5", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	w, _ := strconv.Atoi(whole)
	if w > 100 || (w == 100 && strings.Trim(frac, "0") != "") {
		return "", fmt.Errorf("grade %q is above 100", raw)
	}
	return s, nil
}

// ParseDescriptor checks a descriptive (competency-based) entry: free words the
// school chose, short enough to fit a cell.
func ParseDescriptor(raw string) (string, error) {
	s := strings.Join(strings.Fields(raw), " ")
	if len([]rune(s)) > 40 {
		return "", fmt.Errorf("descriptor %q is longer than 40 characters", s)
	}
	return s, nil
}
