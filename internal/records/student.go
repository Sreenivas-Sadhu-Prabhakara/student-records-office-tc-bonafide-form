package records

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Countries the tool lays documents out for.
const (
	IN = "IN"
	PH = "PH"
)

// Student is one learner in the master. The master is ordinary, correctable
// data; what is issued from it is frozen in the register and never changes when
// the master does.
type Student struct {
	ID            string       `json:"id"`
	AdmissionNo   string       `json:"admissionNo"`
	LastName      string       `json:"lastName"`
	FirstName     string       `json:"firstName"`
	MiddleName    string       `json:"middleName"`
	Sex           string       `json:"sex"` // "F", "M" or "" when not recorded
	DOB           string       `json:"dob"`
	PlaceOfBirth  string       `json:"placeOfBirth"`
	Nationality   string       `json:"nationality"`
	Father        string       `json:"father"`
	Mother        string       `json:"mother"`
	Guardian      string       `json:"guardian"`
	LRN           string       `json:"lrn"`   // Philippines, DepEd Learner Reference Number
	APAAR         string       `json:"apaar"` // India, APAAR ID
	PEN           string       `json:"pen"`   // India, UDISE+ Permanent Education Number
	AdmittedOn    string       `json:"admittedOn"`
	AdmittedClass string       `json:"admittedClass"`
	Years         []YearRecord `json:"years"`
	Changes       []Change     `json:"changes"`
}

// Change is one correction to the master, kept so a later reader can see what
// a document issued before it was printed from.
type Change struct {
	At    string `json:"at"`
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// Subject is one learning area in one year, with the grades the school gave.
type Subject struct {
	Name     string   `json:"name"`
	Semester int      `json:"semester"` // 1 or 2 under the semester scheme, otherwise 0
	Periods  []string `json:"periods"`
	Final    string   `json:"final"`
	Remarks  string   `json:"remarks"`
}

// YearRecord is one school year of a student's academic history, at this
// school or (for the permanent record) at a school attended before.
type YearRecord struct {
	SchoolYear     string    `json:"schoolYear"`
	Level          string    `json:"level"`
	Section        string    `json:"section"`
	OtherSchool    string    `json:"otherSchool"` // blank means this school
	OtherSchoolID  string    `json:"otherSchoolId"`
	Scheme         Scheme    `json:"scheme"`
	Descriptive    bool      `json:"descriptive"`
	Subjects       []Subject `json:"subjects"`
	GeneralAverage string    `json:"generalAverage"`
	Remarks        string    `json:"remarks"` // e.g. "Promoted to Grade 8", as the school decides
	DaysOfSchool   *int      `json:"daysOfSchool"`
	DaysPresent    *int      `json:"daysPresent"`
	Adviser        string    `json:"adviser"`
}

func tidy(s string) string { return strings.Join(strings.Fields(s), " ") }

// NameKey reduces a name to letters and digits, lower case, so "Juan Dela
// Cruz", "juan dela-cruz" and "JUAN DELACRUZ" are recognised as one person.
func NameKey(parts ...string) string {
	var b strings.Builder
	for _, p := range parts {
		for _, r := range strings.ToLower(p) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

var digits12 = regexp.MustCompile(`^\d{12}$`)

// Normalise tidies whitespace and validates the student on its own. Checks
// that need the rest of the master (duplicates, look-alikes) are in Book.
func (s *Student) Normalise() error {
	for _, f := range []*string{&s.AdmissionNo, &s.LastName, &s.FirstName, &s.MiddleName, &s.PlaceOfBirth,
		&s.Nationality, &s.Father, &s.Mother, &s.Guardian, &s.AdmittedClass, &s.APAAR, &s.PEN} {
		*f = tidy(*f)
	}
	s.LRN = strings.ReplaceAll(strings.TrimSpace(s.LRN), " ", "")
	s.Sex = strings.ToUpper(strings.TrimSpace(s.Sex))
	if s.FirstName == "" {
		return fmt.Errorf("a student needs a first name (or the single name they go by)")
	}
	if s.Sex != "" && s.Sex != "F" && s.Sex != "M" {
		return fmt.Errorf("sex %q: use F, M or leave it blank", s.Sex)
	}
	var err error
	if s.DOB, err = ParseDate(s.DOB); err != nil {
		return fmt.Errorf("date of birth: %w", err)
	}
	if s.DOB == "" {
		return fmt.Errorf("a student needs a date of birth: every certificate prints it")
	}
	if s.AdmittedOn, err = ParseDate(s.AdmittedOn); err != nil {
		return fmt.Errorf("date of admission: %w", err)
	}
	if s.AdmittedOn != "" && s.AdmittedOn < s.DOB {
		return fmt.Errorf("the admission date %s is before the date of birth %s", s.AdmittedOn, s.DOB)
	}
	if s.LRN != "" && !digits12.MatchString(s.LRN) {
		return fmt.Errorf("LRN %q: a Learner Reference Number is 12 digits (DepEd Order 22, s. 2012)", s.LRN)
	}
	if s.Years == nil {
		s.Years = []YearRecord{}
	}
	if s.Changes == nil {
		s.Changes = []Change{}
	}
	return nil
}

// FullName prints the name in the order each country's records use:
// "Asha K Rao" in India, "DELA CRUZ, Juan Santos" in the Philippines.
func (s Student) FullName(country string) string {
	if country == PH && s.LastName != "" {
		return strings.TrimSpace(strings.ToUpper(s.LastName) + ", " + tidy(s.FirstName+" "+s.MiddleName))
	}
	return tidy(s.FirstName + " " + s.MiddleName + " " + s.LastName)
}

// Year returns the record for a school year.
func (s Student) Year(schoolYear string) (YearRecord, bool) {
	for _, y := range s.Years {
		if y.SchoolYear == schoolYear {
			return y, true
		}
	}
	return YearRecord{}, false
}

// Latest is the most recent year at this school, which a transfer certificate
// reports as the class last studied.
func (s Student) Latest() (YearRecord, bool) {
	var best YearRecord
	found := false
	for _, y := range s.Years {
		if y.OtherSchool == "" && (!found || y.SchoolYear > best.SchoolYear) {
			best, found = y, true
		}
	}
	return best, found
}

// Normalise validates one year record. The scheme and grades are checked; no
// grade is computed.
func (y *YearRecord) Normalise() error {
	var err error
	if y.SchoolYear, _, err = ParseSchoolYear(y.SchoolYear); err != nil {
		return err
	}
	y.Level, y.Section, y.OtherSchool, y.OtherSchoolID, y.Adviser, y.Remarks =
		tidy(y.Level), tidy(y.Section), tidy(y.OtherSchool), tidy(y.OtherSchoolID), tidy(y.Adviser), tidy(y.Remarks)
	if y.Level == "" {
		return fmt.Errorf("%s: say which grade or class", y.SchoolYear)
	}
	labels := PeriodLabels(y.Scheme)
	if labels == nil {
		return fmt.Errorf("%s: %q is not a grading scheme this tool knows", y.SchoolYear, y.Scheme)
	}
	seen := map[string]bool{}
	for i := range y.Subjects {
		sub := &y.Subjects[i]
		sub.Name, sub.Remarks = tidy(sub.Name), tidy(sub.Remarks)
		if sub.Name == "" {
			return fmt.Errorf("%s: subject %d has no name", y.SchoolYear, i+1)
		}
		key := NameKey(sub.Name) + fmt.Sprint(sub.Semester)
		if seen[key] {
			return fmt.Errorf("%s: %q is listed twice (names are compared without case, spaces or punctuation)", y.SchoolYear, sub.Name)
		}
		seen[key] = true
		if y.Scheme == Semesters {
			if sub.Semester != 1 && sub.Semester != 2 {
				return fmt.Errorf("%s: %q needs semester 1 or 2", y.SchoolYear, sub.Name)
			}
		} else {
			sub.Semester = 0
		}
		if len(sub.Periods) > len(labels) {
			for _, extra := range sub.Periods[len(labels):] {
				if strings.TrimSpace(extra) != "" {
					return fmt.Errorf("%s: %q has more grades than the %d periods of this scheme", y.SchoolYear, sub.Name, len(labels))
				}
			}
		}
		periods := make([]string, len(labels))
		copy(periods, sub.Periods)
		sub.Periods = periods
		check := ParseGrade
		if y.Descriptive {
			check = ParseDescriptor
		}
		for p := range sub.Periods {
			if sub.Periods[p], err = check(sub.Periods[p]); err != nil {
				return fmt.Errorf("%s, %s, %s: %w", y.SchoolYear, sub.Name, labels[p], err)
			}
		}
		if sub.Final, err = check(sub.Final); err != nil {
			return fmt.Errorf("%s, %s, final: %w", y.SchoolYear, sub.Name, err)
		}
	}
	if y.Subjects == nil {
		y.Subjects = []Subject{}
	}
	if y.Descriptive {
		y.GeneralAverage, err = ParseDescriptor(y.GeneralAverage)
	} else {
		y.GeneralAverage, err = ParseGrade(y.GeneralAverage)
	}
	if err != nil {
		return fmt.Errorf("%s, general average: %w", y.SchoolYear, err)
	}
	if y.DaysOfSchool != nil && (*y.DaysOfSchool < 0 || *y.DaysOfSchool > 366) {
		return fmt.Errorf("%s: %d school days is not possible", y.SchoolYear, *y.DaysOfSchool)
	}
	if y.DaysPresent != nil {
		if *y.DaysPresent < 0 {
			return fmt.Errorf("%s: days present cannot be negative", y.SchoolYear)
		}
		if y.DaysOfSchool == nil {
			return fmt.Errorf("%s: days present needs the number of school days beside it", y.SchoolYear)
		}
		if *y.DaysPresent > *y.DaysOfSchool {
			return fmt.Errorf("%s: %d days present is more than the %d school days", y.SchoolYear, *y.DaysPresent, *y.DaysOfSchool)
		}
	}
	return nil
}
