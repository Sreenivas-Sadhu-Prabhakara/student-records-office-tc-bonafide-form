package records

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

func at(minutes int) time.Time { return t0.Add(time.Duration(minutes) * time.Minute) }

func ip(n int) *int { return &n }

// indianBook is a made-up school with one student and one year.
func indianBook(t *testing.T) (*Book, Student) {
	t.Helper()
	b := New()
	if err := b.SetSchool(School{Country: "in", Name: "Example Public School", Head: "R. Iyer", HeadTitle: "Principal", Registrar: "M. Das"}); err != nil {
		t.Fatal(err)
	}
	s, err := b.AddStudent(Student{AdmissionNo: "A-101", FirstName: "Asha", LastName: "Rao", Sex: "F", DOB: "2012-08-15",
		Father: "K. Rao", Nationality: "Indian", AdmittedOn: "2018-06-04", AdmittedClass: "Class 1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	s, err = b.PutYear(s.ID, YearRecord{SchoolYear: "2025-2026", Level: "Class 8", Section: "B", Scheme: TwoTerms,
		Subjects:     []Subject{{Name: "English", Periods: []string{"78", "81"}, Final: "80"}, {Name: "Mathematics", Periods: []string{"65", ""}, Final: ""}},
		DaysOfSchool: ip(210), DaysPresent: ip(198)}, false, at(0))
	if err != nil {
		t.Fatal(err)
	}
	return b, s
}

func tcRequest(id string) IssueRequest {
	return IssueRequest{Kind: KindTC, StudentID: id, By: "M. Das", ApplicationDate: "2026-12-20", LeavingDate: "2026-12-18",
		LeavingReason: "Family moved to Pune", Promotion: "Yes, to Class 9", Conduct: "Good"}
}

func field(d Doc, label string) string {
	for _, f := range d.Fields {
		if f.Label == label {
			return f.Value
		}
	}
	return "<missing>"
}

// Hazard 1: a second original transfer certificate lets one child sit on two
// schools' rolls. The register refuses it until the first is cancelled or
// replaced, and a cancelled number is never handed out again.
func TestOneTransferCertificateInForce(t *testing.T) {
	b, s := indianBook(t)
	first, err := b.Issue(tcRequest(s.ID), at(1))
	if err != nil {
		t.Fatal(err)
	}
	if first.Serial != "TC-2026-0001" {
		t.Fatalf("serial %s", first.Serial)
	}
	if _, err := b.Issue(tcRequest(s.ID), at(2)); err == nil || !strings.Contains(err.Error(), "TC-2026-0001 is already in force") {
		t.Fatalf("a second original was not refused: %v", err)
	}
	if _, err := b.Cancel(first.Serial, "issued to the wrong parent", "M. Das", at(3)); err != nil {
		t.Fatal(err)
	}
	second, err := b.Issue(tcRequest(s.ID), at(4))
	if err != nil {
		t.Fatal(err)
	}
	if second.Serial != "TC-2026-0002" {
		t.Fatalf("a cancelled number was reused or skipped: %s", second.Serial)
	}
	// a correction replaces the one in force
	req := tcRequest(s.ID)
	req.Supersedes, req.Conduct = second.Serial, "Very good"
	if _, err := b.Issue(req, at(5)); err == nil {
		t.Fatal("a correction without a reason was accepted")
	}
	req.Reason = "conduct entered wrongly"
	third, err := b.Issue(req, at(6))
	if err != nil {
		t.Fatal(err)
	}
	st := b.Statuses()
	if st[second.Serial].SupersededBy != third.Serial || st[third.Serial].Active() == false {
		t.Fatalf("supersede not replayed: %+v", st[second.Serial])
	}
	if !strings.Contains(third.Doc.Banner, "replaces "+second.Serial) {
		t.Fatalf("correction not marked on the paper: %q", third.Doc.Banner)
	}
	if _, err := b.Duplicate(second.Serial, "lost", "M. Das", at(7)); err == nil {
		t.Fatal("a duplicate of a replaced certificate was issued")
	}
}

// Hazard 2: a reprint or duplicate drawn from today's master would quietly
// differ from the paper the family holds. Both reproduce the frozen original.
func TestReprintAndDuplicateUseTheFrozenDocument(t *testing.T) {
	b, s := indianBook(t)
	e, err := b.Issue(tcRequest(s.ID), at(1))
	if err != nil {
		t.Fatal(err)
	}
	s.FirstName = "Aasha"
	var ce *ConfirmError
	if _, err := b.UpdateStudent(s, false, at(2)); !errors.As(err, &ce) || ce.Items[0] != "TC-2026-0001 Transfer Certificate issued 2026-12-29" {
		t.Fatalf("the stale certificate was not named before saving: %v", err)
	}
	if b.Students[0].FirstName != "Asha" {
		t.Fatal("the correction was saved before it was confirmed")
	}
	if _, err := b.UpdateStudent(s, true, at(2)); err != nil {
		t.Fatal(err)
	}
	if ch := b.Students[0].Changes; ch[len(ch)-1].Old != "Asha" || ch[len(ch)-1].New != "Aasha" {
		t.Fatalf("change not logged: %+v", ch)
	}
	if _, err := b.PrintOf(e.Serial, 2); err == nil {
		t.Fatal("an unrecorded print number was drawn")
	}
	if _, err := b.Reprint(e.Serial, "", "M. Das", at(3)); err == nil {
		t.Fatal("a reprint without a reason was recorded")
	}
	n, err := b.Reprint(e.Serial, "printer jam", "M. Das", at(3))
	if err != nil || n != 2 {
		t.Fatalf("reprint %d %v", n, err)
	}
	p, err := b.PrintOf(e.Serial, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.Doc.StudentName != "Asha Rao" || !reflect.DeepEqual(p.Doc, *e.Doc) {
		t.Fatalf("reprint is not the issued document: %q", p.Doc.StudentName)
	}
	d, err := b.Duplicate(e.Serial, "original lost in a flood", "M. Das", at(4))
	if err != nil {
		t.Fatal(err)
	}
	if d.Serial != "TC-2026-0001/D1" || d.Doc.StudentName != "Asha Rao" || !strings.HasPrefix(d.Doc.Banner, "DUPLICATE 1 of TC-2026-0001") {
		t.Fatalf("duplicate %s %q %q", d.Serial, d.Doc.StudentName, d.Doc.Banner)
	}
	if got := b.Statuses()[e.Serial].Duplicates; len(got) != 1 {
		t.Fatalf("duplicates %v", got)
	}
	// cancelling the original withdraws its duplicate too
	if _, err := b.Cancel(e.Serial, "found to be obtained by fraud", "R. Iyer", at(5)); err != nil {
		t.Fatal(err)
	}
	if b.Statuses()[d.Serial].Active() {
		t.Fatal("a duplicate stayed in force after its original was cancelled")
	}
	if _, err := b.Reprint(d.Serial, "again", "M. Das", at(6)); err == nil {
		t.Fatal("a withdrawn duplicate was reprinted")
	}
}

// Hazard 3: the tool must not invent a grade. Blanks stay blank, nothing is
// averaged, and a comma is refused rather than guessed.
func TestGradesPrintExactlyAsEntered(t *testing.T) {
	b, s := indianBook(t)
	e, err := b.Issue(IssueRequest{Kind: KindReportIN, StudentID: s.ID, SchoolYear: "2025-2026", By: "M. Das"}, at(1))
	if err != nil {
		t.Fatal(err)
	}
	tb := e.Doc.Tables[0]
	if !reflect.DeepEqual(tb.Head, []string{"Learning area", "Term 1", "Term 2", "Final", "Remarks"}) {
		t.Fatalf("head %v", tb.Head)
	}
	if !reflect.DeepEqual(tb.Rows[1], []string{"Mathematics", "65", "—", "—", "—"}) {
		t.Fatalf("a blank grade was filled in: %v", tb.Rows[1])
	}
	if tb.Foot[0] != "General average: —" {
		t.Fatalf("a general average was computed: %v", tb.Foot)
	}
	for raw, ok := range map[string]bool{"85": true, "85.5": true, "100": true, "100.00": true, "": true,
		"85,5": false, "1,00": false, "100.5": false, "101": false, "-3": false, "8O": false, "85.555": false} {
		_, err := ParseGrade(raw)
		if (err == nil) != ok {
			t.Errorf("ParseGrade(%q) err=%v", raw, err)
		}
	}
	if _, err := ParseGrade("85,5"); err == nil || !strings.Contains(err.Error(), "comma") {
		t.Fatalf("comma message: %v", err)
	}
	y := YearRecord{SchoolYear: "2025-2026", Level: "Class 8", Scheme: TwoTerms, Subjects: []Subject{{Name: "Maths"}, {Name: "maths "}}}
	if err := y.Normalise(); err == nil {
		t.Fatal("one subject typed two ways was accepted as two")
	}
	y = YearRecord{SchoolYear: "2025-2026", Level: "8", Scheme: TwoTerms, DaysOfSchool: ip(10), DaysPresent: ip(11)}
	if err := y.Normalise(); err == nil {
		t.Fatal("more days present than school days was accepted")
	}
	y = YearRecord{SchoolYear: "2025-2026", Level: "8", Scheme: TwoTerms, Subjects: []Subject{{Name: "Art", Periods: []string{"1", "2", "3"}}}}
	if err := y.Normalise(); err == nil {
		t.Fatal("a third grade under a two-term scheme was silently dropped")
	}
}

// Hazard 3b: the wrong grading layout for the year. The Philippine suggestion
// follows the year and level, and senior high splits into semesters.
func TestPhilippineSchemesAndForms(t *testing.T) {
	cases := []struct {
		year, level string
		want        Scheme
		desc        bool
	}{
		{"2025-2026", "Grade 7", Quarters, false},
		{"2026-2027", "Grade 7", Terms, false},
		{"2026-2027", "Grade 1", Terms, true},
		{"2025-2026", "Grade 1", Quarters, false},
		{"2026-2027", "Grade 11", Semesters, false},
		{"2019-2020", "Grade 12", Semesters, false},
	}
	for _, c := range cases {
		got, ok := Suggest(PH, c.year, c.level)
		if !ok || got.Scheme != c.want || got.Descriptive != c.desc {
			t.Errorf("%s %s: %+v", c.year, c.level, got)
		}
	}
	if _, ok := Suggest(IN, "2026-2027", "Class 7"); ok {
		t.Fatal("an Indian school was told which scheme to use")
	}

	b := New()
	if err := b.SetSchool(School{Country: PH, Name: "Example Learning Center", Head: "L. Santos"}); err != nil {
		t.Fatal(err)
	}
	s, err := b.AddStudent(Student{FirstName: "Juan", MiddleName: "Santos", LastName: "Dela Cruz", Sex: "M", DOB: "2010-02-01", LRN: "123456789012"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutYear(s.ID, YearRecord{SchoolYear: "2026-2027", Level: "Grade 11", Scheme: Semesters, Subjects: []Subject{{Name: "Oral Communication", Periods: []string{"88"}}}}, false, at(0)); err == nil {
		t.Fatal("a senior-high subject with no semester was accepted")
	}
	if _, err := b.PutYear(s.ID, YearRecord{SchoolYear: "2026-2027", Level: "Grade 11", Scheme: Semesters, Subjects: []Subject{
		{Name: "Oral Communication", Semester: 1, Periods: []string{"88", "90"}, Final: "89"},
		{Name: "Reading and Writing", Semester: 2, Periods: []string{"85"}}}}, false, at(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutYear(s.ID, YearRecord{SchoolYear: "2025-2026", Level: "Grade 10", Scheme: Quarters, OtherSchool: "Other National High School",
		Subjects: []Subject{{Name: "Filipino", Periods: []string{"80", "82", "84", "86"}, Final: "83", Remarks: "Passed"}}, GeneralAverage: "83"}, false, at(0)); err != nil {
		t.Fatal(err)
	}
	sf9, err := b.Issue(IssueRequest{Kind: KindSF9, StudentID: s.ID, SchoolYear: "2026-2027", By: "Registrar"}, at(1))
	if err != nil {
		t.Fatal(err)
	}
	if sf9.Doc.FormNote != "School Form 9 (SF9), formerly Form 138" || len(sf9.Doc.Tables) != 2 || sf9.Doc.Tables[1].Rows[0][0] != "Reading and Writing" {
		t.Fatalf("SF9 layout: %q %d tables", sf9.Doc.FormNote, len(sf9.Doc.Tables))
	}
	if field(*sf9.Doc, "LRN") != "123456789012" || sf9.Doc.StudentName != "DELA CRUZ, Juan Santos" {
		t.Fatalf("learner block: %v", sf9.Doc.Fields)
	}
	if _, err := b.Issue(IssueRequest{Kind: KindSF9, StudentID: s.ID, SchoolYear: "2026-2027", By: "Registrar"}, at(2)); err == nil {
		t.Fatal("a second SF9 for the same year was issued alongside the first")
	}
	sf10, err := b.Issue(IssueRequest{Kind: KindSF10, StudentID: s.ID, By: "Registrar"}, at(3))
	if err != nil {
		t.Fatal(err)
	}
	if sf10.Doc.FormNote != "School Form 10 (SF10), formerly Form 137" || !strings.HasPrefix(sf10.Doc.Tables[0].Caption, "School year 2025-2026 · Grade 10 · Other National High School") {
		t.Fatalf("SF10 history not oldest first or other school missing: %q", sf10.Doc.Tables[0].Caption)
	}
	if _, err := b.Issue(IssueRequest{Kind: KindTC, StudentID: s.ID, By: "x"}, at(4)); err == nil {
		t.Fatal("an Indian TC was issued by a Philippine school")
	}
	if _, err := b.AddStudent(Student{FirstName: "Ana", DOB: "2011-01-01", LRN: "12345"}, false); err == nil {
		t.Fatal("an 5-digit LRN was accepted")
	}
	if _, err := b.AddStudent(Student{FirstName: "Ana", DOB: "2011-01-01", LRN: "123456789012"}, false); err == nil {
		t.Fatal("one LRN on two learners was accepted")
	}
}

// Hazard 4: the date of birth in words must say the same date as the figures.
func TestDateInWords(t *testing.T) {
	for iso, want := range map[string]string{
		"2010-08-15": "Fifteenth August Two Thousand Ten",
		"2000-01-01": "First January Two Thousand",
		"1999-12-31": "Thirty-first December One Thousand Nine Hundred Ninety-nine",
		"2012-02-29": "Twenty-ninth February Two Thousand Twelve",
		"2021-03-22": "Twenty-second March Two Thousand Twenty-one",
		"2005-11-03": "Third November Two Thousand Five",
	} {
		if got := DateInWords(iso); got != want {
			t.Errorf("%s: %q, want %q", iso, got, want)
		}
	}
	if LongDate("2010-02-01") != "1 February 2010" {
		t.Fatal(LongDate("2010-02-01"))
	}
	if _, err := ParseDate("01/02/2010"); err == nil {
		t.Fatal("an ambiguous date was accepted")
	}
	if AgeOn("2012-08-15", "2026-08-14") != 13 || AgeOn("2012-08-15", "2026-08-15") != 14 {
		t.Fatal("age")
	}
	b, s := indianBook(t)
	e, err := b.Issue(tcRequest(s.ID), at(1))
	if err != nil {
		t.Fatal(err)
	}
	if field(*e.Doc, "Date of birth (in figures)") != "15 August 2012 (2012-08-15)" || field(*e.Doc, "Date of birth (in words)") != "Fifteenth August Two Thousand Twelve" {
		t.Fatal(e.Doc.Fields)
	}
	if field(*e.Doc, "Attendance in the last school year") != "210 school days, 198 days present" {
		t.Fatal(field(*e.Doc, "Attendance in the last school year"))
	}
	req := tcRequest(s.ID)
	req.LeavingDate = "2027-01-05"
	if _, err := b.Prepare(req, at(2)); err == nil {
		t.Fatal("a leaving date after today was accepted")
	}
}

// Hazard 5: a verification that reassures wrongly. An unknown serial is never
// "valid", a wrong code says so, a cancelled document says so, and a data file
// edited behind the tool's back is reported as damaged.
func TestVerify(t *testing.T) {
	b, s := indianBook(t)
	e, err := b.Issue(tcRequest(s.ID), at(1))
	if err != nil {
		t.Fatal(err)
	}
	code := CheckCode(e.Digest)
	if r := b.Verify(e.Serial + " " + code); r.Outcome != VerifyMatch || r.Doc == nil {
		t.Fatalf("own code: %+v", r)
	}
	if r := b.Verify(QRText(e.Serial, e.Digest)); r.Outcome != VerifyMatch {
		t.Fatalf("QR text: %+v", r)
	}
	if r := b.Verify("tc-2026-0001 " + strings.ToLower(code)); r.Outcome != VerifyMatch {
		t.Fatalf("lower case: %+v", r)
	}
	if r := b.Verify("TC-2026-0099 " + code); r.Outcome != VerifyUnknown || r.Doc != nil || !strings.Contains(r.Headline, "NOT in this register") {
		t.Fatalf("unknown serial: %+v", r)
	}
	if r := b.Verify(e.Serial + " 0000-0000-0000"); r.Outcome != VerifyMismatch {
		t.Fatalf("wrong code: %+v", r)
	}
	if r := b.Verify(e.Serial); r.Outcome != VerifyUnreadable {
		t.Fatalf("no code: %+v", r)
	}
	if _, err := b.Cancel(e.Serial, "wrong student", "R. Iyer", at(2)); err != nil {
		t.Fatal(err)
	}
	if r := b.Verify(e.Serial + " " + code); r.Outcome != VerifyMatch || !strings.Contains(r.Headline, "CANCELLED") {
		t.Fatalf("cancelled: %+v", r)
	}
	// someone edits the stored certificate in the data file
	raw, _ := json.Marshal(b)
	raw = []byte(strings.Replace(string(raw), "Family moved to Pune", "Family moved to Delhi", 1))
	var forged Book
	if err := json.Unmarshal(raw, &forged); err != nil {
		t.Fatal(err)
	}
	if r := forged.Verify(e.Serial + " " + code); r.Outcome != VerifyDamaged {
		t.Fatalf("tampered file verified: %+v", r)
	}
	if c := VerifyChain(forged.Entries); c.OK || c.BrokeAt != 0 {
		t.Fatalf("chain: %+v", c)
	}
	if _, err := forged.Reprint(e.Serial, "x", "y", at(3)); err == nil {
		t.Fatal("a broken register accepted a new entry")
	}
}

// The hash chain names the entry where it breaks, and an unknown version tag
// is a break rather than a silent pass.
func TestHashChain(t *testing.T) {
	b, s := indianBook(t)
	for i := 0; i < 3; i++ {
		if _, err := b.Issue(IssueRequest{Kind: KindBonafide, StudentID: s.ID, SchoolYear: "2025-2026", By: "M. Das", Purpose: "bank account " + string(rune('A'+i))}, at(i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if c := VerifyChain(b.Entries); !c.OK || c.Entries != 3 {
		t.Fatalf("%+v", c)
	}
	mut := append([]Entry(nil), b.Entries...)
	mut[1].Reason = "edited"
	if c := VerifyChain(mut); c.OK || c.BrokeAt != 1 {
		t.Fatalf("edit: %+v", c)
	}
	removed := []Entry{b.Entries[0], b.Entries[2]}
	if c := VerifyChain(removed); c.OK || c.BrokeAt != 1 {
		t.Fatalf("removal: %+v", c)
	}
	mut = append([]Entry(nil), b.Entries...)
	mut[2].V = "sro-entry-v9"
	if c := VerifyChain(mut); c.OK || c.BrokeAt != 2 {
		t.Fatalf("version: %+v", c)
	}
}

// Replay must not depend on the order entries are read in.
func TestReplayOrderIndependent(t *testing.T) {
	b, s := indianBook(t)
	e, _ := b.Issue(tcRequest(s.ID), at(1))
	b.Reprint(e.Serial, "jam", "M. Das", at(2))
	b.Duplicate(e.Serial, "lost", "M. Das", at(3))
	req := tcRequest(s.ID)
	req.Supersedes, req.Reason = e.Serial, "typo"
	if _, err := b.Issue(req, at(4)); err != nil {
		t.Fatal(err)
	}
	want := Replay(b.Entries)
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20; i++ {
		shuffled := append([]Entry(nil), b.Entries...)
		r.Shuffle(len(shuffled), func(a, c int) { shuffled[a], shuffled[c] = shuffled[c], shuffled[a] })
		if got := Replay(shuffled); !reflect.DeepEqual(got, want) {
			t.Fatalf("replay differs for order %d", i)
		}
	}
	if want[e.Serial].Prints != 2 || want[e.Serial].SupersededBy != "TC-2026-0002" || want[e.Serial+"/D1"].Active() {
		t.Fatalf("%+v", want[e.Serial])
	}
}

// Look-alike names and repeated certificates need the office's confirmation.
func TestLookalikesAndRepeats(t *testing.T) {
	b, _ := indianBook(t)
	var ce *ConfirmError
	if _, err := b.AddStudent(Student{FirstName: "asha", LastName: "Rao.", DOB: "2012-08-15"}, false); !errors.As(err, &ce) || !strings.Contains(ce.Items[0], "same date of birth") {
		t.Fatalf("look-alike not shown: %v", err)
	}
	if _, err := b.AddStudent(Student{FirstName: "asha", LastName: "Rao.", DOB: "2012-08-15"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AddStudent(Student{FirstName: "Ravi", DOB: "2012-01-01", AdmissionNo: "a 101"}, true); err == nil {
		t.Fatal("an admission number typed differently was accepted twice")
	}
	req := IssueRequest{Kind: KindBonafide, StudentID: "S1", SchoolYear: "2025-2026", By: "M. Das", Purpose: "Bank account"}
	if _, err := b.Issue(req, at(1)); err != nil {
		t.Fatal(err)
	}
	req.Purpose = "bank  account"
	if _, err := b.Issue(req, at(2)); !errors.As(err, &ce) {
		t.Fatalf("the same certificate twice in a day was not questioned: %v", err)
	}
	req.Confirm = true
	if _, err := b.Issue(req, at(3)); err != nil {
		t.Fatal(err)
	}
}

// Hazard 6: a bonafide certificate for a child who has left must not say they
// are studying here.
func TestBonafideAfterTransfer(t *testing.T) {
	b, s := indianBook(t)
	cur, err := b.Prepare(IssueRequest{Kind: KindBonafide, StudentID: s.ID, SchoolYear: "2025-2026", By: "M. Das", Purpose: "scholarship"}, at(1))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cur.Paragraphs[0], "is a bonafide student of Example Public School, studying in Class 8, section B in the academic year 2025-2026") {
		t.Fatal(cur.Paragraphs[0])
	}
	if _, err := b.Prepare(IssueRequest{Kind: KindBonafide, StudentID: s.ID, SchoolYear: "2026-2027", By: "M. Das", Purpose: "x"}, at(1)); err == nil {
		t.Fatal("a bonafide certificate for a year with no record was prepared")
	}
	if _, err := b.Issue(tcRequest(s.ID), at(2)); err != nil {
		t.Fatal(err)
	}
	past, err := b.Prepare(IssueRequest{Kind: KindBonafide, StudentID: s.ID, By: "M. Das", Purpose: "visa"}, at(3))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(past.Paragraphs[0], "was a bonafide student") || !strings.Contains(past.Paragraphs[0], "until 18 December 2026") || strings.Contains(past.Paragraphs[0], " is a ") {
		t.Fatal(past.Paragraphs[0])
	}
}

func TestClockAndPublishing(t *testing.T) {
	b, s := indianBook(t)
	e, err := b.Issue(tcRequest(s.ID), at(10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Reprint(e.Serial, "jam", "M. Das", at(5)); err == nil || !strings.Contains(err.Error(), "clock") {
		t.Fatalf("a back-dated entry was recorded: %v", err)
	}
	if _, err := b.MarkPublished(e.Serial, "2027-01-01", "M. Das", at(11)); err == nil {
		t.Fatal("a future website date was accepted")
	}
	if _, err := b.MarkPublished(e.Serial, "2026-12-29", "M. Das", at(11)); err != nil {
		t.Fatal(err)
	}
	if b.Statuses()[e.Serial].Published != "2026-12-29" {
		t.Fatal("not marked")
	}
	if _, err := b.MarkPublished(e.Serial, "2026-12-29", "M. Das", at(12)); err == nil {
		t.Fatal("marked twice")
	}
	if err := b.RemoveStudent(s.ID); err == nil {
		t.Fatal("a student with documents was removed")
	}
	if err := b.SetSchool(School{Country: PH, Name: "x"}); err == nil {
		t.Fatal("the country changed under issued documents")
	}
}

func TestPrepareRefusesMissingFacts(t *testing.T) {
	b := New()
	if _, err := b.Prepare(IssueRequest{Kind: KindTC}, at(0)); err == nil {
		t.Fatal("issued with no school set up")
	}
	b, s := indianBook(t)
	for name, mut := range map[string]func(*IssueRequest){
		"no issuer":    func(r *IssueRequest) { r.By = "" },
		"no conduct":   func(r *IssueRequest) { r.Conduct = " " },
		"no reason":    func(r *IssueRequest) { r.LeavingReason = "" },
		"no applied":   func(r *IssueRequest) { r.ApplicationDate = "" },
		"before admit": func(r *IssueRequest) { r.LeavingDate = "2017-01-01" },
	} {
		r := tcRequest(s.ID)
		mut(&r)
		if _, err := b.Prepare(r, at(1)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := b.Prepare(IssueRequest{Kind: KindBonafide, StudentID: s.ID, SchoolYear: "2025-2026", By: "x"}, at(1)); err == nil {
		t.Fatal("a certificate with no purpose")
	}
	if len(b.Entries) != 0 {
		t.Fatal("Prepare recorded something")
	}
}

// Review, MSME-713: a school year added after a whole-history document was
// issued is missing from it. Saving it names the document first: an SF10 for
// any year that had begun by the issue date, a TC (which prints the latest
// year at this school) only for a later year at this school.
func TestYearAddedAfterWholeHistoryDocumentIsNamed(t *testing.T) {
	b, s := indianBook(t)
	tc, err := b.Issue(tcRequest(s.ID), at(1))
	if err != nil {
		t.Fatal(err)
	}
	// An earlier year at another school does not change what the TC states.
	if _, err := b.PutYear(s.ID, YearRecord{SchoolYear: "2024-2025", Level: "Class 7", Scheme: TwoTerms, OtherSchool: "Old School"}, false, at(2)); err != nil {
		t.Fatalf("an earlier year elsewhere was refused: %v", err)
	}
	// The current year, typed in after the TC, makes its "class last studied" out of date.
	current := YearRecord{SchoolYear: "2026-2027", Level: "Class 9", Scheme: TwoTerms}
	var ce *ConfirmError
	if _, err := b.PutYear(s.ID, current, false, at(3)); !errors.As(err, &ce) || len(ce.Items) != 1 || !strings.HasPrefix(ce.Items[0], tc.Serial) {
		t.Fatalf("a later year saved without naming %s: %v", tc.Serial, err)
	}
	if len(b.Students[b.Find(s.ID)].Years) != 2 {
		t.Fatal("a refused save changed the record")
	}
	if _, err := b.PutYear(s.ID, current, true, at(4)); err != nil {
		t.Fatalf("confirmed save: %v", err)
	}

	p := New()
	if err := p.SetSchool(School{Country: PH, Name: "Example Learning Center"}); err != nil {
		t.Fatal(err)
	}
	j, _ := p.AddStudent(Student{FirstName: "Juan", LastName: "Dela Cruz", DOB: "2011-03-01"}, false)
	if _, err := p.PutYear(j.ID, YearRecord{SchoolYear: "2025-2026", Level: "Grade 9", Scheme: Quarters, Subjects: []Subject{{Name: "Filipino", Final: "90"}}}, false, at(0)); err != nil {
		t.Fatal(err)
	}
	sf10, err := p.Issue(IssueRequest{Kind: KindSF10, StudentID: j.ID, By: "J. Santos"}, at(1))
	if err != nil {
		t.Fatal(err)
	}
	prev := YearRecord{SchoolYear: "2024-2025", Level: "Grade 8", Scheme: Quarters, OtherSchool: "Old School"}
	if _, err := p.PutYear(j.ID, prev, false, at(2)); !errors.As(err, &ce) || !strings.HasPrefix(ce.Items[0], sf10.Serial) {
		t.Fatalf("a year added after %s saved without naming it: %v", sf10.Serial, err)
	}
	if _, err := p.PutYear(j.ID, YearRecord{SchoolYear: "2027-2028", Level: "Grade 11", Scheme: Semesters}, false, at(3)); err != nil {
		t.Fatalf("a year that began after the issue was refused: %v", err)
	}
}
