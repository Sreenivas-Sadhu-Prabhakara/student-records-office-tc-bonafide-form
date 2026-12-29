package records

import (
	"fmt"
	"strconv"
	"strings"
)

// This file is the ONE place every document's layout is defined: which kinds
// exist in which country, their titles and form names, every field label, the
// certificate wording and the grade tables. Nothing else in the tool decides
// what a document says.
//
// None of these layouts is a reproduction of a prescribed form. The Indian
// state boards each prescribe their own transfer-certificate format, which this
// tool has not checked, and the DepEd templates for School Form 9 and School
// Form 10 were not read in full (the 2026-2027 three-term versions are disputed
// between sources). Every layout here is this tool's own working layout. The
// interface, the README and every printed document say so; check it against
// your board's or DepEd's current template before you issue from it.

// LayoutNote is printed at the foot of every document and shown in the app.
const LayoutNote = "Layout: this school's working layout, prepared with an Open MSME tool. It is not a reproduction of the prescribed form; the school has to check it against the current official template."

// Kind is a type of document the office issues.
type Kind string

const (
	KindTC        Kind = "tc"
	KindBonafide  Kind = "bonafide"
	KindReportIN  Kind = "report"
	KindGoodMoral Kind = "goodmoral"
	KindSF9       Kind = "sf9"
	KindSF10      Kind = "sf10"
)

// KindInfo describes a kind for the interface and the register.
type KindInfo struct {
	Code     Kind   `json:"code"`
	Country  string `json:"country"`
	Prefix   string `json:"prefix"`
	Title    string `json:"title"`
	FormNote string `json:"formNote"`
	// PerYear kinds need a school year; OnePerStudent and PerYear kinds allow
	// one active original at a time (the rest may be issued again and again).
	PerYear       bool `json:"perYear"`
	OnePerStudent bool `json:"onePerStudent"`
	NeedsPurpose  bool `json:"needsPurpose"`
}

var kinds = []KindInfo{
	{KindTC, IN, "TC", "Transfer Certificate", "", false, true, false},
	{KindBonafide, IN, "BON", "Bonafide Certificate", "", true, false, true},
	{KindReportIN, IN, "PR", "Progress Report", "", true, false, false},
	{KindGoodMoral, PH, "GMC", "Certificate of Good Moral Character", "", true, false, true},
	{KindSF9, PH, "SF9", "Learner's Progress Report Card", "School Form 9 (SF9), formerly Form 138", true, false, false},
	{KindSF10, PH, "SF10", "Learner's Permanent Academic Record", "School Form 10 (SF10), formerly Form 137", false, false, false},
}

// Kinds lists the kinds a school in country can issue.
func Kinds(country string) []KindInfo {
	var out []KindInfo
	for _, k := range kinds {
		if k.Country == country {
			out = append(out, k)
		}
	}
	return out
}

// KindOf looks a kind up; ok is false for an unknown one.
func KindOf(k Kind) (KindInfo, bool) {
	for _, info := range kinds {
		if info.Code == k {
			return info, true
		}
	}
	return KindInfo{}, false
}

// Field is one labelled line of a document.
type Field struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Table is a grade table.
type Table struct {
	Caption string     `json:"caption"`
	Head    []string   `json:"head"`
	Rows    [][]string `json:"rows"`
	Foot    []string   `json:"foot"`
}

// Signatory is a signature line.
type Signatory struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

// Letterhead is the school as printed on a document.
type Letterhead struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Authority string `json:"authority"`
	IDLabel   string `json:"idLabel"`
	ID        string `json:"id"`
	Contact   string `json:"contact"`
}

// Doc is a document exactly as issued. It is built once, frozen into the
// register and hashed; a reprint draws this, never the current master.
type Doc struct {
	Kind        Kind        `json:"kind"`
	Serial      string      `json:"serial"`
	Title       string      `json:"title"`
	FormNote    string      `json:"formNote"`
	Country     string      `json:"country"`
	School      Letterhead  `json:"school"`
	Banner      string      `json:"banner"`
	Paragraphs  []string    `json:"paragraphs"`
	Fields      []Field     `json:"fields"`
	Tables      []Table     `json:"tables"`
	Signatories []Signatory `json:"signatories"`
	IssuedOn    string      `json:"issuedOn"`
	StudentName string      `json:"studentName"`
	Footnote    string      `json:"footnote"`
}

// IssueRequest is what the office types when it issues a document.
type IssueRequest struct {
	Kind       Kind   `json:"kind"`
	StudentID  string `json:"studentId"`
	SchoolYear string `json:"schoolYear"`
	Supersedes string `json:"supersedes"` // serial of the document this one corrects
	Reason     string `json:"reason"`     // why it supersedes
	By         string `json:"by"`         // who in the office issued it
	Confirm    bool   `json:"confirm"`
	// transfer certificate
	ApplicationDate string `json:"applicationDate"`
	LeavingDate     string `json:"leavingDate"`
	LeavingReason   string `json:"leavingReason"`
	Promotion       string `json:"promotion"`
	BoardExam       string `json:"boardExam"`
	Conduct         string `json:"conduct"`
	Remarks         string `json:"remarks"`
	// certificates
	Purpose     string `json:"purpose"`
	ConfirmedBy string `json:"confirmedBy"`
}

// leftInfo is the transfer certificate already issued to the student, if any,
// so a later bonafide certificate speaks in the past tense.
type leftInfo struct {
	Serial, LeavingDate, IssuedOn string
}

type buildInput struct {
	School   School
	Student  Student
	Req      IssueRequest
	Serial   string
	IssuedOn string
	Left     *leftInfo
}

const notRecorded = "Not recorded"

func orNot(s string) string {
	if strings.TrimSpace(s) == "" {
		return notRecorded
	}
	return s
}

func dateWithISO(iso string) string {
	if iso == "" {
		return notRecorded
	}
	return LongDate(iso) + " (" + iso + ")"
}

func levelText(y YearRecord) string {
	if y.Section != "" {
		return y.Level + ", section " + y.Section
	}
	return y.Level
}

func attendance(y YearRecord) string {
	if y.DaysOfSchool == nil {
		return notRecorded
	}
	present := "days present not recorded"
	if y.DaysPresent != nil {
		present = strconv.Itoa(*y.DaysPresent) + " days present"
	}
	return strconv.Itoa(*y.DaysOfSchool) + " school days, " + present
}

func parents(s Student) string {
	var parts []string
	if s.Father != "" {
		parts = append(parts, "Father: "+s.Father)
	}
	if s.Mother != "" {
		parts = append(parts, "Mother: "+s.Mother)
	}
	if s.Guardian != "" {
		parts = append(parts, "Guardian: "+s.Guardian)
	}
	return orNot(strings.Join(parts, "; "))
}

func letterhead(s School) Letterhead {
	var contact []string
	for _, c := range []string{s.Phone, s.Email} {
		if c != "" {
			contact = append(contact, c)
		}
	}
	return Letterhead{s.Name, s.Address, s.Authority, s.IDLabel, s.ID, strings.Join(contact, " · ")}
}

func (in buildInput) year() (YearRecord, error) {
	y, ok := in.Student.Year(in.Req.SchoolYear)
	if !ok {
		return y, fmt.Errorf("the student has no record for school year %q: add it under Students first", in.Req.SchoolYear)
	}
	return y, nil
}

// build lays a document out. It refuses rather than print a blank where the
// record is missing something the document has to state.
func build(in buildInput) (Doc, error) {
	info, ok := KindOf(in.Req.Kind)
	if !ok {
		return Doc{}, fmt.Errorf("%q is not a document this tool issues", in.Req.Kind)
	}
	st, country := in.Student, in.School.Country
	d := Doc{
		Kind: info.Code, Serial: in.Serial, Title: info.Title, FormNote: info.FormNote, Country: country,
		School: letterhead(in.School), IssuedOn: in.IssuedOn, StudentName: st.FullName(country), Footnote: LayoutNote,
		Paragraphs: []string{}, Fields: []Field{}, Tables: []Table{}, Signatories: []Signatory{},
	}
	r := in.Req
	switch info.Code {
	case KindTC:
		latest, ok := st.Latest()
		if !ok {
			return Doc{}, fmt.Errorf("the student has no school year at this school recorded, so the class last studied cannot be stated")
		}
		var subjects []string
		for _, s := range latest.Subjects {
			subjects = append(subjects, s.Name)
		}
		admitted := notRecorded
		if st.AdmittedOn != "" {
			admitted = LongDate(st.AdmittedOn) + ", " + orNot(st.AdmittedClass)
		}
		ids := []Field{}
		if st.PEN != "" {
			ids = append(ids, Field{"PEN (UDISE+)", st.PEN})
		}
		if st.APAAR != "" {
			ids = append(ids, Field{"APAAR ID", st.APAAR})
		}
		d.Fields = append([]Field{
			{"Admission number", orNot(st.AdmissionNo)},
			{"Name of the student", d.StudentName},
			{"Parents or guardian", parents(st)},
			{"Nationality", orNot(st.Nationality)},
			{"Date of birth (in figures)", dateWithISO(st.DOB)},
			{"Date of birth (in words)", DateInWords(st.DOB)},
			{"Date of admission and class", admitted},
			{"Class last studied", levelText(latest) + ", school year " + latest.SchoolYear},
			{"Last school or board examination taken, with result", orNot(r.BoardExam)},
			{"Whether qualified for promotion to a higher class", r.Promotion},
			{"Subjects studied", orNot(strings.Join(subjects, ", "))},
			{"Attendance in the last school year", attendance(latest)},
			{"General conduct", r.Conduct},
			{"Date of application for the certificate", dateWithISO(r.ApplicationDate)},
			{"Date on which the student left the school", dateWithISO(r.LeavingDate)},
			{"Reason for leaving", r.LeavingReason},
		}, ids...)
		if r.Remarks != "" {
			d.Fields = append(d.Fields, Field{"Remarks", r.Remarks})
		}
		d.Signatories = []Signatory{{"Class teacher", ""}, {"Checked by", in.School.Registrar}, {"Principal", in.School.Head}}

	case KindBonafide, KindGoodMoral:
		if in.Left != nil {
			d.Paragraphs = append(d.Paragraphs, certPast(info.Code, in))
		} else {
			y, err := in.year()
			if err != nil {
				return Doc{}, err
			}
			d.Paragraphs = append(d.Paragraphs, certPresent(info.Code, in, y))
		}
		d.Paragraphs = append(d.Paragraphs, "The date of birth in the school's records is "+LongDate(st.DOB)+" ("+DateInWords(st.DOB)+").",
			"This certificate is issued on request, for the following purpose only: "+r.Purpose+".")
		d.Signatories = []Signatory{{headTitle(in.School), in.School.Head}}

	case KindSF9, KindReportIN:
		y, err := in.year()
		if err != nil {
			return Doc{}, err
		}
		if len(y.Subjects) == 0 {
			return Doc{}, fmt.Errorf("school year %s has no subjects recorded, so there is no report to print", y.SchoolYear)
		}
		d.Fields = learnerFields(st, country, d.StudentName)
		d.Fields = append(d.Fields,
			Field{"Grade or class", levelText(y)}, Field{"School year", y.SchoolYear}, Field{"Adviser or class teacher", orNot(y.Adviser)},
			Field{"Attendance", attendance(y)})
		d.Tables = gradeTables(y, "")
		d.Signatories = []Signatory{{"Adviser or class teacher", y.Adviser}, {headTitle(in.School), in.School.Head}}

	case KindSF10:
		if len(st.Years) == 0 {
			return Doc{}, fmt.Errorf("the student has no school years recorded, so there is no permanent record to print")
		}
		d.Fields = learnerFields(st, country, d.StudentName)
		d.Fields = append(d.Fields, Field{"Date of birth", dateWithISO(st.DOB)}, Field{"Place of birth", orNot(st.PlaceOfBirth)},
			Field{"Parents or guardian", parents(st)})
		years := append([]YearRecord(nil), st.Years...)
		for i := 1; i < len(years); i++ { // oldest first
			for j := i; j > 0 && years[j].SchoolYear < years[j-1].SchoolYear; j-- {
				years[j], years[j-1] = years[j-1], years[j]
			}
		}
		for _, y := range years {
			school := in.School.Name
			if y.OtherSchool != "" {
				school = y.OtherSchool
				if y.OtherSchoolID != "" {
					school += " (School ID " + y.OtherSchoolID + ")"
				}
			}
			caption := "School year " + y.SchoolYear + " · " + levelText(y) + " · " + school
			tables := gradeTables(y, caption)
			last := &tables[len(tables)-1]
			last.Foot = append(last.Foot, "Attendance: "+attendance(y))
			d.Tables = append(d.Tables, tables...)
		}
		d.Paragraphs = append(d.Paragraphs, "I certify that this is a true record of "+d.StudentName+", prepared from the records of this school on "+LongDate(in.IssuedOn)+".")
		d.Signatories = []Signatory{{"Registrar or records in-charge", in.School.Registrar}, {headTitle(in.School), in.School.Head}}
	}
	if r.Supersedes != "" {
		d.Banner = "CORRECTED DOCUMENT: replaces " + r.Supersedes + ", which is withdrawn. Reason: " + r.Reason
	}
	return d, nil
}

func headTitle(s School) string {
	if s.HeadTitle != "" {
		return s.HeadTitle
	}
	return "Head of school"
}

func learnerFields(st Student, country, name string) []Field {
	f := []Field{{"Name", name}}
	if country == PH {
		f = append(f, Field{"LRN", orNot(st.LRN)})
	} else {
		f = append(f, Field{"Admission number", orNot(st.AdmissionNo)})
	}
	sex := map[string]string{"F": "Female", "M": "Male"}[st.Sex]
	return append(f, Field{"Sex", orNot(sex)})
}

func certPresent(k Kind, in buildInput, y YearRecord) string {
	st, name := in.Student, in.Student.FullName(in.School.Country)
	if k == KindGoodMoral {
		id := ""
		if st.LRN != "" {
			id = ", LRN " + st.LRN + ","
		}
		return "This is to certify that " + name + id + " is a learner of " + in.School.Name + " in " + levelText(y) +
			" for school year " + y.SchoolYear + " and, to the knowledge of this school, has shown good moral character."
	}
	adm := ""
	if st.AdmissionNo != "" {
		adm = " (admission number " + st.AdmissionNo + ")"
	}
	return "This is to certify that " + name + adm + " is a bonafide student of " + in.School.Name + ", studying in " +
		levelText(y) + " in the academic year " + y.SchoolYear + ". " + parents(st) + "."
}

func certPast(k Kind, in buildInput) string {
	st, name := in.Student, in.Student.FullName(in.School.Country)
	last := ""
	if y, ok := st.Latest(); ok {
		last = ", last in " + levelText(y) + " in " + y.SchoolYear
	}
	from := ""
	if st.AdmittedOn != "" {
		from = " from " + LongDate(st.AdmittedOn)
	}
	word := "a bonafide student"
	if k == KindGoodMoral {
		word = "a learner"
	}
	s := "This is to certify that " + name + " was " + word + " of " + in.School.Name + from + " until " +
		LongDate(in.Left.LeavingDate) + last + ". Transfer Certificate " + in.Left.Serial + " was issued on " + LongDate(in.Left.IssuedOn) + "."
	if k == KindGoodMoral {
		s += " To the knowledge of this school, the learner showed good moral character while enrolled."
	}
	return s
}

const blank = "—"

func cell(s string) string {
	if s == "" {
		return blank
	}
	return s
}

// gradeTables prints the grades exactly as entered. A blank is printed as a
// dash and explained, never as zero.
func gradeTables(y YearRecord, caption string) []Table {
	labels := PeriodLabels(y.Scheme)
	head := append(append([]string{"Learning area"}, labels...), "Final", "Remarks")
	mk := func(cap string, semester int) Table {
		t := Table{Caption: cap, Head: head, Rows: [][]string{}, Foot: []string{}}
		for _, s := range y.Subjects {
			if s.Semester != semester {
				continue
			}
			row := []string{s.Name}
			for _, p := range s.Periods {
				row = append(row, cell(p))
			}
			t.Rows = append(t.Rows, append(row, cell(s.Final), cell(s.Remarks)))
		}
		return t
	}
	var out []Table
	if y.Scheme == Semesters {
		for sem := 1; sem <= 2; sem++ {
			c := "Semester " + strconv.Itoa(sem)
			if caption != "" {
				c = caption + " · " + c
			}
			out = append(out, mk(c, sem))
		}
	} else {
		out = []Table{mk(caption, 0)}
	}
	last := &out[len(out)-1]
	last.Foot = append(last.Foot, "General average: "+cell(y.GeneralAverage))
	if y.Remarks != "" {
		last.Foot = append(last.Foot, "Remarks: "+y.Remarks)
	}
	if y.Descriptive {
		last.Foot = append(last.Foot, "Descriptive, competency-based entries, as recorded by the school.")
	}
	last.Foot = append(last.Foot, blank+" means no entry was recorded. Grades are printed exactly as the school entered them; this tool computes no grade.")
	return out
}
