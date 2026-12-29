package records

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// School is the office's own settings, printed on every letterhead.
type School struct {
	Country   string `json:"country"` // IN or PH; decides which documents exist
	Name      string `json:"name"`
	Address   string `json:"address"`
	Authority string `json:"authority"` // e.g. "Affiliated to CBSE, No. 1234567" or "DepEd Region VII, Division of Cebu City"
	IDLabel   string `json:"idLabel"`   // e.g. "UDISE code" or "School ID"
	ID        string `json:"id"`
	Head      string `json:"head"`
	HeadTitle string `json:"headTitle"`
	Registrar string `json:"registrar"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	CBSE      bool   `json:"cbse"` // CBSE-affiliated: transfer certificates go on the school website
}

// Book is everything the office keeps: settings, the student master and the
// issuance register. It is what the data file holds.
type Book struct {
	School      School    `json:"school"`
	Students    []Student `json:"students"`
	Entries     []Entry   `json:"entries"`
	NextStudent int       `json:"nextStudent"`
}

// New is an empty book.
func New() *Book { return &Book{Students: []Student{}, Entries: []Entry{}, NextStudent: 1} }

// Normalise fills nil slices after loading a file.
func (b *Book) Normalise() {
	if b.Students == nil {
		b.Students = []Student{}
	}
	if b.Entries == nil {
		b.Entries = []Entry{}
	}
	if b.NextStudent < 1 {
		b.NextStudent = len(b.Students) + 1
	}
	for i := range b.Students {
		if b.Students[i].Years == nil {
			b.Students[i].Years = []YearRecord{}
		}
		if b.Students[i].Changes == nil {
			b.Students[i].Changes = []Change{}
		}
	}
}

// SetSchool validates and stores the settings. The country cannot change once
// anything is issued: the documents already in the register belong to it.
func (b *Book) SetSchool(s School) error {
	s.Country = strings.ToUpper(strings.TrimSpace(s.Country))
	if s.Country != IN && s.Country != PH {
		return fmt.Errorf("country %q: choose IN (India) or PH (Philippines)", s.Country)
	}
	if len(b.Entries) > 0 && b.School.Country != "" && s.Country != b.School.Country {
		return fmt.Errorf("documents are already issued as a school in %s; the country cannot change", b.School.Country)
	}
	for _, f := range []*string{&s.Name, &s.Authority, &s.IDLabel, &s.ID, &s.Head, &s.HeadTitle, &s.Registrar, &s.Phone, &s.Email} {
		*f = tidy(*f)
	}
	s.Address = strings.TrimSpace(s.Address)
	if s.Name == "" {
		return errors.New("the school needs a name: it heads every document")
	}
	if s.Country == PH {
		s.CBSE = false
	}
	b.School = s
	return nil
}

// Find returns the index of a student, or -1.
func (b *Book) Find(id string) int {
	for i, s := range b.Students {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// ConfirmError means the change is allowed but the office must see something
// first and send it again with confirm set.
type ConfirmError struct {
	Message string   `json:"message"`
	Items   []string `json:"items"`
}

func (e *ConfirmError) Error() string { return e.Message + ": " + strings.Join(e.Items, "; ") }

// lookalikes names the other students whose name reduces to the same letters,
// so "Juan Dela Cruz" and "Juan dela Cruz" are not silently two people.
func (b *Book) lookalikes(s Student) []string {
	key := NameKey(s.FirstName, s.LastName)
	var out []string
	for _, o := range b.Students {
		if o.ID == s.ID {
			continue
		}
		if NameKey(o.FirstName, o.LastName) == key {
			same := "born " + o.DOB
			if o.DOB == s.DOB {
				same = "same date of birth"
			}
			out = append(out, o.ID+" "+o.FullName(b.School.Country)+" ("+same+")")
		}
	}
	return out
}

func (b *Book) checkUnique(s Student) error {
	for _, o := range b.Students {
		if o.ID == s.ID {
			continue
		}
		if s.LRN != "" && o.LRN == s.LRN {
			return fmt.Errorf("LRN %s already belongs to %s (%s): a learner has one LRN", s.LRN, o.FullName(b.School.Country), o.ID)
		}
		if s.AdmissionNo != "" && NameKey(o.AdmissionNo) == NameKey(s.AdmissionNo) {
			return fmt.Errorf("admission number %s already belongs to %s (%s)", s.AdmissionNo, o.FullName(b.School.Country), o.ID)
		}
	}
	return nil
}

// AddStudent adds a learner. A look-alike name is shown and needs confirm.
func (b *Book) AddStudent(s Student, confirm bool) (Student, error) {
	s.ID = ""
	s.Years, s.Changes = nil, nil
	if err := s.Normalise(); err != nil {
		return Student{}, err
	}
	if err := b.checkUnique(s); err != nil {
		return Student{}, err
	}
	if l := b.lookalikes(s); len(l) > 0 && !confirm {
		return Student{}, &ConfirmError{"a student with the same name is already in the master; add this one only if it is a different person", l}
	}
	s.ID = "S" + strconv.Itoa(b.NextStudent)
	b.NextStudent++
	b.Students = append(b.Students, s)
	return s, nil
}

var masterFields = []struct {
	name string
	get  func(Student) string
}{
	{"admission number", func(s Student) string { return s.AdmissionNo }},
	{"last name", func(s Student) string { return s.LastName }},
	{"first name", func(s Student) string { return s.FirstName }},
	{"middle name", func(s Student) string { return s.MiddleName }},
	{"sex", func(s Student) string { return s.Sex }},
	{"date of birth", func(s Student) string { return s.DOB }},
	{"place of birth", func(s Student) string { return s.PlaceOfBirth }},
	{"nationality", func(s Student) string { return s.Nationality }},
	{"father", func(s Student) string { return s.Father }},
	{"mother", func(s Student) string { return s.Mother }},
	{"guardian", func(s Student) string { return s.Guardian }},
	{"LRN", func(s Student) string { return s.LRN }},
	{"APAAR ID", func(s Student) string { return s.APAAR }},
	{"PEN", func(s Student) string { return s.PEN }},
	{"date of admission", func(s Student) string { return s.AdmittedOn }},
	{"class at admission", func(s Student) string { return s.AdmittedClass }},
}

// staleDocs names the active documents of a student issued before now; they
// still show whatever the master said when they were issued.
func (b *Book) staleDocs(studentID string, onlyYear string) []string {
	var out []string
	for _, st := range b.Statuses() {
		if st.StudentID != studentID || !st.Active() {
			continue
		}
		if onlyYear != "" && st.Scope != "" && st.Scope != onlyYear && st.Kind != KindSF10 {
			continue
		}
		info, _ := KindOf(st.Kind)
		out = append(out, st.Serial+" "+info.Title+" issued "+st.IssuedOn)
	}
	return out
}

// UpdateStudent corrects master details. The change is logged, field by field.
// If the student already has documents in force, the office is shown which
// ones still carry the old details before the correction is saved.
func (b *Book) UpdateStudent(s Student, confirm bool, now time.Time) (Student, error) {
	i := b.Find(s.ID)
	if i < 0 {
		return Student{}, fmt.Errorf("no student %q", s.ID)
	}
	old := b.Students[i]
	s.Years, s.Changes = old.Years, old.Changes
	if err := s.Normalise(); err != nil {
		return Student{}, err
	}
	if err := b.checkUnique(s); err != nil {
		return Student{}, err
	}
	var changes []Change
	at := now.Format(time.RFC3339)
	for _, f := range masterFields {
		if f.get(old) != f.get(s) {
			changes = append(changes, Change{at, f.name, f.get(old), f.get(s)})
		}
	}
	if len(changes) == 0 {
		return old, nil
	}
	if !confirm {
		if l := b.lookalikes(s); len(l) > 0 && NameKey(old.FirstName, old.LastName) != NameKey(s.FirstName, s.LastName) {
			return Student{}, &ConfirmError{"after this change the name matches another student", l}
		}
		if stale := b.staleDocs(s.ID, ""); len(stale) > 0 {
			return Student{}, &ConfirmError{"these documents in force were issued from the old details and will not change; issue a corrected one for each that the change affects", stale}
		}
	}
	s.Changes = append(s.Changes, changes...)
	b.Students[i] = s
	return s, nil
}

// PutYear adds or replaces one school year of a student's history.
func (b *Book) PutYear(studentID string, y YearRecord, confirm bool, now time.Time) (Student, error) {
	i := b.Find(studentID)
	if i < 0 {
		return Student{}, fmt.Errorf("no student %q", studentID)
	}
	if err := y.Normalise(); err != nil {
		return Student{}, err
	}
	st := b.Students[i]
	at := -1
	for j, old := range st.Years {
		if old.SchoolYear == y.SchoolYear {
			at = j
		}
	}
	if at >= 0 && !confirm {
		if stale := b.staleDocs(studentID, y.SchoolYear); len(stale) > 0 {
			return Student{}, &ConfirmError{"these documents in force were printed from the old " + y.SchoolYear + " record and will not change; issue a corrected one for each that the change affects", stale}
		}
	}
	if at < 0 && !confirm {
		// A year added late is missing from every whole-history document (SF10, TC, a certificate citing the TC)
		// issued while that year had already begun.
		_, start, _ := ParseSchoolYear(y.SchoolYear)
		latest, _ := st.Latest()
		// SF10 prints every year; a TC and the certificates citing it print only the latest year at this school.
		newLatest := y.OtherSchool == "" && y.SchoolYear > latest.SchoolYear
		var missing []string
		for _, s := range b.Statuses() {
			issued, _ := strconv.Atoi(strings.SplitN(s.IssuedOn, "-", 2)[0])
			if s.StudentID == studentID && s.Active() && s.Scope == "" && start <= issued && (s.Kind == KindSF10 || newLatest) {
				info, _ := KindOf(s.Kind)
				missing = append(missing, s.Serial+" "+info.Title+" issued "+s.IssuedOn)
			}
		}
		if len(missing) > 0 {
			return Student{}, &ConfirmError{"these documents in force were printed without the " + y.SchoolYear + " record and will not show it; issue a corrected one for each that the change affects", missing}
		}
	}
	what := "added"
	if at >= 0 {
		st.Years[at] = y
		what = "changed"
	} else {
		st.Years = append(st.Years, y)
	}
	st.Changes = append(st.Changes, Change{now.Format(time.RFC3339), "school year " + y.SchoolYear, "", what})
	b.Students[i] = st
	return st, nil
}

// RemoveYear deletes a year record that nothing has been issued from.
func (b *Book) RemoveYear(studentID, schoolYear string, now time.Time) error {
	i := b.Find(studentID)
	if i < 0 {
		return fmt.Errorf("no student %q", studentID)
	}
	for _, st := range b.Statuses() {
		if st.StudentID == studentID && (st.Scope == schoolYear || st.Kind == KindSF10 || st.Kind == KindTC) {
			return fmt.Errorf("%s has been issued from this student's records; correct the year instead of removing it", st.Serial)
		}
	}
	s := b.Students[i]
	for j, y := range s.Years {
		if y.SchoolYear == schoolYear {
			s.Years = append(s.Years[:j], s.Years[j+1:]...)
			s.Changes = append(s.Changes, Change{now.Format(time.RFC3339), "school year " + schoolYear, "", "removed"})
			b.Students[i] = s
			return nil
		}
	}
	return fmt.Errorf("no school year %s for %s", schoolYear, studentID)
}

// RemoveStudent deletes a student typed in by mistake. Once anything has been
// issued to them they stay: the register refers to them.
func (b *Book) RemoveStudent(id string) error {
	i := b.Find(id)
	if i < 0 {
		return fmt.Errorf("no student %q", id)
	}
	for _, e := range b.Entries {
		if e.StudentID == id {
			return fmt.Errorf("%s has documents in the register and cannot be removed", id)
		}
	}
	b.Students = append(b.Students[:i], b.Students[i+1:]...)
	return nil
}
