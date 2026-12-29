package records

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The issuance register
//
// Every document the office issues, and everything that later happens to it,
// is an entry appended to the register: an original issue, a duplicate in place
// of a lost original, a recorded reprint, a cancellation, and (for a
// CBSE-affiliated school) the office's own note that a transfer certificate was
// put on the school website. Nothing in the register is ever edited or deleted,
// and no code in this tool does either. A document's state — in force,
// cancelled, replaced by a corrected one — is worked out by replaying the
// entries, never stored.
//
// Each entry carries the SHA-256 of the previous entry, so the register is a
// hash chain: altering, removing or reordering an entry in the data file breaks
// the chain at that entry, and VerifyChain names where.

// EntryVersion tags the canonical form an entry was hashed under. A later
// version adds a new tag and keeps hashing old entries under theirs.
const EntryVersion = "sro-entry-v1"

// Operations recorded in the register.
const (
	OpIssue     = "issue"
	OpDuplicate = "duplicate"
	OpReprint   = "reprint"
	OpCancel    = "cancel"
	OpPublish   = "publish"
)

// Entry is one line of the register.
type Entry struct {
	V          string `json:"v"`
	Seq        int    `json:"seq"`
	Op         string `json:"op"`
	Serial     string `json:"serial"` // the document's serial (new for issue and duplicate)
	Ref        string `json:"ref"`    // issue: the serial it supersedes; duplicate: the original
	Kind       Kind   `json:"kind"`
	StudentID  string `json:"studentId"`
	Scope      string `json:"scope"`      // the school year, for per-year kinds
	RecordedAt string `json:"recordedAt"` // the machine's clock when the entry was made
	EventDate  string `json:"eventDate"`  // a date the office asserts (publish: the day it went on the website)
	Reason     string `json:"reason"`
	By         string `json:"by"`
	Purpose    string `json:"purpose"`
	Confirmed  string `json:"confirmedBy"`
	Doc        *Doc   `json:"doc,omitempty"`
	Digest     string `json:"digest"`
	Prev       string `json:"prev"`
	Hash       string `json:"hash"`
}

type canon struct{ strings.Builder }

func (c *canon) f(name, value string) {
	c.WriteString(name)
	c.WriteByte('=')
	c.WriteString(strconv.Itoa(len(value)))
	c.WriteByte(':')
	c.WriteString(value)
	c.WriteString(";\n")
}

// Canonical is the exact text a document's digest is taken over. Every value is
// length-prefixed, so nothing typed into a field can pass for a field boundary.
func (d Doc) Canonical() string {
	var c canon
	c.WriteString("sro-doc-v1\n")
	c.f("kind", string(d.Kind))
	c.f("serial", d.Serial)
	c.f("title", d.Title)
	c.f("formNote", d.FormNote)
	c.f("country", d.Country)
	c.f("school.name", d.School.Name)
	c.f("school.address", d.School.Address)
	c.f("school.authority", d.School.Authority)
	c.f("school.idLabel", d.School.IDLabel)
	c.f("school.id", d.School.ID)
	c.f("school.contact", d.School.Contact)
	c.f("banner", d.Banner)
	c.f("paragraphs", strconv.Itoa(len(d.Paragraphs)))
	for _, p := range d.Paragraphs {
		c.f("p", p)
	}
	c.f("fields", strconv.Itoa(len(d.Fields)))
	for _, x := range d.Fields {
		c.f("label", x.Label)
		c.f("value", x.Value)
	}
	c.f("tables", strconv.Itoa(len(d.Tables)))
	for _, t := range d.Tables {
		c.f("caption", t.Caption)
		c.f("head", strconv.Itoa(len(t.Head)))
		for _, h := range t.Head {
			c.f("h", h)
		}
		c.f("rows", strconv.Itoa(len(t.Rows)))
		for _, r := range t.Rows {
			c.f("cells", strconv.Itoa(len(r)))
			for _, x := range r {
				c.f("c", x)
			}
		}
		c.f("foot", strconv.Itoa(len(t.Foot)))
		for _, x := range t.Foot {
			c.f("ft", x)
		}
	}
	c.f("signatories", strconv.Itoa(len(d.Signatories)))
	for _, s := range d.Signatories {
		c.f("role", s.Role)
		c.f("name", s.Name)
	}
	c.f("issuedOn", d.IssuedOn)
	c.f("studentName", d.StudentName)
	c.f("footnote", d.Footnote)
	return c.String()
}

// Digest is the SHA-256 of the canonical document, in hex.
func (d Doc) Digest() string {
	sum := sha256.Sum256([]byte(d.Canonical()))
	return hex.EncodeToString(sum[:])
}

// CheckCode is the short form of a digest printed beside the serial, for
// verifying a paper over the telephone: 12 hex digits in three groups.
func CheckCode(digest string) string {
	if len(digest) < 12 {
		return ""
	}
	d := strings.ToUpper(digest[:12])
	return d[:4] + "-" + d[4:8] + "-" + d[8:12]
}

// QRText is what the QR on a document encodes.
func QRText(serial, digest string) string { return "SRO1 " + serial + " " + digest }

func (e Entry) hashInput() (string, error) {
	if e.V != EntryVersion {
		return "", fmt.Errorf("entry %d is tagged %q, a version this tool does not know", e.Seq, e.V)
	}
	var c canon
	c.WriteString(e.V + "\n")
	for _, kv := range [][2]string{
		{"seq", strconv.Itoa(e.Seq)}, {"op", e.Op}, {"serial", e.Serial}, {"ref", e.Ref}, {"kind", string(e.Kind)},
		{"student", e.StudentID}, {"scope", e.Scope}, {"recordedAt", e.RecordedAt}, {"eventDate", e.EventDate},
		{"reason", e.Reason}, {"by", e.By}, {"purpose", e.Purpose}, {"confirmedBy", e.Confirmed},
		{"digest", e.Digest}, {"prev", e.Prev},
	} {
		c.f(kv[0], kv[1])
	}
	if e.Doc != nil {
		c.f("doc", e.Doc.Canonical())
	} else {
		c.f("doc", "")
	}
	return c.String(), nil
}

func (e Entry) computeHash() (string, error) {
	in, err := e.hashInput()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(in))
	return hex.EncodeToString(sum[:]), nil
}

// ChainResult is the outcome of re-walking the register.
type ChainResult struct {
	OK      bool   `json:"ok"`
	Entries int    `json:"entries"`
	BrokeAt int    `json:"brokeAt"` // index of the first bad entry, -1 when OK
	Problem string `json:"problem"`
}

// VerifyChain re-walks the register and names the first entry that does not
// hash to what the next one recorded, or whose document no longer matches its
// own digest.
func VerifyChain(entries []Entry) ChainResult {
	prev := ""
	for i, e := range entries {
		bad := func(p string) ChainResult {
			return ChainResult{false, len(entries), i, fmt.Sprintf("entry %d (%s %s): %s", i, e.Op, e.Serial, p)}
		}
		if e.Seq != i+1 {
			return bad(fmt.Sprintf("numbered %d where %d was expected: an entry is missing or out of order", e.Seq, i+1))
		}
		if e.Prev != prev {
			return bad("does not follow the entry before it: an entry was removed, inserted or changed")
		}
		h, err := e.computeHash()
		if err != nil {
			return bad(err.Error())
		}
		if h != e.Hash {
			return bad("its contents no longer match its hash: it was edited after it was recorded")
		}
		if e.Doc != nil && e.Doc.Digest() != e.Digest {
			return bad("its document no longer matches its digest")
		}
		prev = e.Hash
	}
	return ChainResult{true, len(entries), -1, ""}
}

// Status is a document's state, replayed from the register.
type Status struct {
	Serial       string   `json:"serial"`
	Op           string   `json:"op"`
	Of           string   `json:"of"` // for a duplicate, the original
	Kind         Kind     `json:"kind"`
	StudentID    string   `json:"studentId"`
	StudentName  string   `json:"studentName"`
	Scope        string   `json:"scope"`
	IssuedOn     string   `json:"issuedOn"`
	RecordedAt   string   `json:"recordedAt"`
	Digest       string   `json:"digest"`
	CheckCode    string   `json:"checkCode"`
	Supersedes   string   `json:"supersedes"`
	SupersededBy string   `json:"supersededBy"`
	Cancelled    string   `json:"cancelled"` // the reason, when cancelled
	CancelledAt  string   `json:"cancelledAt"`
	Duplicates   []string `json:"duplicates"`
	Prints       int      `json:"prints"`
	Published    string   `json:"published"`
	LeavingDate  string   `json:"leavingDate"`
}

// Active is a document in force: not cancelled, not replaced.
func (s Status) Active() bool { return s.Cancelled == "" && s.SupersededBy == "" }

// State names the state in words.
func (s Status) State() string {
	switch {
	case s.Cancelled != "":
		return "cancelled"
	case s.SupersededBy != "":
		return "replaced by " + s.SupersededBy
	}
	return "in force"
}

// Replay works every document's state out of the entries. It does two passes —
// documents first, then what happened to them — so the answer does not depend
// on the order the entries are read in.
func Replay(entries []Entry) map[string]*Status {
	out := map[string]*Status{}
	for _, e := range entries {
		if e.Op != OpIssue && e.Op != OpDuplicate {
			continue
		}
		st := &Status{Serial: e.Serial, Op: e.Op, Kind: e.Kind, StudentID: e.StudentID, Scope: e.Scope,
			RecordedAt: e.RecordedAt, Digest: e.Digest, CheckCode: CheckCode(e.Digest), Prints: 1, Duplicates: []string{}}
		if e.Doc != nil {
			st.IssuedOn, st.StudentName = e.Doc.IssuedOn, e.Doc.StudentName
		}
		if e.Kind == KindTC {
			st.LeavingDate = e.EventDate
		}
		if e.Op == OpIssue {
			st.Supersedes = e.Ref
		} else {
			st.Of = e.Ref
		}
		out[e.Serial] = st
	}
	for _, e := range entries {
		switch e.Op {
		case OpIssue:
			if old, ok := out[e.Ref]; ok && e.Ref != "" {
				old.SupersededBy = e.Serial
			}
		case OpDuplicate:
			if orig, ok := out[e.Ref]; ok {
				orig.Duplicates = append(orig.Duplicates, e.Serial)
			}
		case OpReprint:
			if st, ok := out[e.Serial]; ok {
				st.Prints++
			}
		case OpCancel:
			if st, ok := out[e.Serial]; ok {
				st.Cancelled, st.CancelledAt = e.Reason, e.RecordedAt
			}
		case OpPublish:
			if st, ok := out[e.Serial]; ok {
				st.Published = e.EventDate
			}
		}
	}
	for _, st := range out {
		sort.Strings(st.Duplicates)
		// a duplicate is only as good as its original
		if orig, ok := out[st.Of]; ok && st.Op == OpDuplicate && st.Active() {
			st.Cancelled, st.CancelledAt, st.SupersededBy = orig.Cancelled, orig.CancelledAt, orig.SupersededBy
		}
	}
	return out
}

// Statuses replays this book's register.
func (b *Book) Statuses() map[string]*Status { return Replay(b.Entries) }

// List is every document, newest first.
func (b *Book) List() []Status {
	var out []Status
	for _, st := range b.Statuses() {
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RecordedAt != out[j].RecordedAt {
			return out[i].RecordedAt > out[j].RecordedAt
		}
		return out[i].Serial > out[j].Serial
	})
	if out == nil {
		out = []Status{}
	}
	return out
}

// append records an entry at the end of the chain. The machine's clock may not
// run behind the last entry: that is how a back-dated issue would look.
func (b *Book) append(e Entry, now time.Time) (Entry, error) {
	if !VerifyChain(b.Entries).OK {
		return Entry{}, errors.New("the register's hash chain is broken; nothing more can be recorded until the data file is restored from a backup (see Verify)")
	}
	at := now.Format(time.RFC3339)
	if n := len(b.Entries); n > 0 {
		last, err := time.Parse(time.RFC3339, b.Entries[n-1].RecordedAt)
		if err == nil && now.Before(last) {
			return Entry{}, fmt.Errorf("this computer's clock (%s) is behind the last register entry (%s); correct the clock before issuing", at, b.Entries[n-1].RecordedAt)
		}
		e.Prev = b.Entries[n-1].Hash
	}
	e.V, e.Seq, e.RecordedAt = EntryVersion, len(b.Entries)+1, at
	if e.Doc != nil {
		e.Digest = e.Doc.Digest()
	}
	h, err := e.computeHash()
	if err != nil {
		return Entry{}, err
	}
	e.Hash = h
	b.Entries = append(b.Entries, e)
	return e, nil
}

// nextSerial is PREFIX-YEAR-NNNN, counted per kind per calendar year of issue.
// Cancelled numbers are never reused: the count runs over every issue ever
// recorded.
func (b *Book) nextSerial(prefix string, year int) string {
	stem := fmt.Sprintf("%s-%d-", prefix, year)
	high := 0
	for _, e := range b.Entries {
		if e.Op == OpIssue && strings.HasPrefix(e.Serial, stem) {
			if n, err := strconv.Atoi(strings.TrimPrefix(e.Serial, stem)); err == nil && n > high {
				high = n
			}
		}
	}
	return fmt.Sprintf("%s%04d", stem, high+1)
}

func need(value, what string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", what)
	}
	return nil
}

// Prepare checks a request against the register and lays the document out,
// without recording anything. Issue records what Prepare returns.
func (b *Book) Prepare(r IssueRequest, now time.Time) (Doc, error) {
	if b.School.Name == "" || b.School.Country == "" {
		return Doc{}, errors.New("fill in the school's name and country under School & data first: they head every document")
	}
	info, ok := KindOf(r.Kind)
	if !ok {
		return Doc{}, fmt.Errorf("%q is not a document this tool issues", r.Kind)
	}
	if info.Country != b.School.Country {
		return Doc{}, fmt.Errorf("%s is a document for schools in %s; this school is set to %s", info.Title, info.Country, b.School.Country)
	}
	i := b.Find(r.StudentID)
	if i < 0 {
		return Doc{}, fmt.Errorf("choose a student: %q is not in the master", r.StudentID)
	}
	st := b.Students[i]
	for _, f := range []*string{&r.By, &r.Reason, &r.LeavingReason, &r.Promotion, &r.BoardExam, &r.Conduct, &r.Remarks, &r.Purpose, &r.ConfirmedBy, &r.Supersedes} {
		*f = tidy(*f)
	}
	r.Supersedes = strings.ToUpper(r.Supersedes)
	if err := need(r.By, "the name of the person issuing it"); err != nil {
		return Doc{}, err
	}
	today := now.Format("2006-01-02")
	if !info.PerYear {
		r.SchoolYear = ""
	} else if (info.Code != KindBonafide && info.Code != KindGoodMoral) || b.activeTC(st.ID) == nil {
		var err error
		if r.SchoolYear, _, err = ParseSchoolYear(r.SchoolYear); err != nil {
			return Doc{}, err
		}
	}
	if info.NeedsPurpose {
		if err := need(r.Purpose, "the purpose the certificate is requested for"); err != nil {
			return Doc{}, err
		}
	}
	if info.Code == KindGoodMoral {
		if err := need(r.ConfirmedBy, "who confirmed the learner's conduct record (guidance office or adviser)"); err != nil {
			return Doc{}, err
		}
	}
	if info.Code == KindTC {
		var err error
		for _, d := range []struct {
			v    *string
			what string
		}{{&r.ApplicationDate, "date of application"}, {&r.LeavingDate, "date of leaving"}} {
			if *d.v, err = ParseDate(*d.v); err != nil {
				return Doc{}, fmt.Errorf("%s: %w", d.what, err)
			}
			if *d.v == "" {
				return Doc{}, fmt.Errorf("the %s is required", d.what)
			}
			if *d.v > today {
				return Doc{}, fmt.Errorf("the %s %s is after today, %s", d.what, *d.v, today)
			}
		}
		if st.AdmittedOn != "" && r.LeavingDate < st.AdmittedOn {
			return Doc{}, fmt.Errorf("the date of leaving %s is before the date of admission %s", r.LeavingDate, st.AdmittedOn)
		}
		for _, f := range []struct{ v, what string }{{r.LeavingReason, "the reason for leaving"}, {r.Promotion, "whether the student qualified for promotion"}, {r.Conduct, "general conduct"}} {
			if err := need(f.v, f.what); err != nil {
				return Doc{}, err
			}
		}
	}

	statuses := b.Statuses()
	if r.Supersedes != "" {
		old, ok := statuses[r.Supersedes]
		switch {
		case !ok:
			return Doc{}, fmt.Errorf("%s is not in the register", r.Supersedes)
		case old.Op != OpIssue:
			return Doc{}, fmt.Errorf("%s is a duplicate copy; correct its original, %s, instead", r.Supersedes, old.Of)
		case !old.Active():
			return Doc{}, fmt.Errorf("%s is already %s", r.Supersedes, old.State())
		case old.Kind != r.Kind || old.StudentID != r.StudentID:
			return Doc{}, fmt.Errorf("%s is a different document or a different student's", r.Supersedes)
		case info.PerYear && old.Scope != r.SchoolYear:
			return Doc{}, fmt.Errorf("%s is for school year %s, not %s", r.Supersedes, old.Scope, r.SchoolYear)
		}
		if err := need(r.Reason, "the reason for the correction"); err != nil {
			return Doc{}, err
		}
	} else if blocking := b.blocking(statuses, info, r); blocking != nil {
		what := "a transfer certificate is issued once"
		if info.PerYear {
			what = "one " + info.Title + " is in force per school year"
		}
		return Doc{}, fmt.Errorf("%s is already in force for this student (issued %s) and %s. Reprint it, issue a duplicate if the original is lost, or issue a corrected one that replaces it",
			blocking.Serial, blocking.IssuedOn, what)
	}
	if info.NeedsPurpose && r.Supersedes == "" && !r.Confirm {
		for _, s := range statuses {
			if s.Active() && s.Kind == r.Kind && s.StudentID == r.StudentID && s.IssuedOn == today && b.purposeOf(s.Serial) == NameKey(r.Purpose) {
				return Doc{}, &ConfirmError{"the same certificate for the same purpose was already issued today; reprint it instead, or confirm a second one", []string{s.Serial}}
			}
		}
	}

	var left *leftInfo
	if tc := b.activeTC(st.ID); tc != nil && (info.Code == KindBonafide || info.Code == KindGoodMoral) {
		left = &leftInfo{tc.Serial, tc.LeavingDate, tc.IssuedOn}
	}
	serial := b.nextSerial(info.Prefix, now.Year())
	return build(buildInput{School: b.School, Student: st, Req: r, Serial: serial, IssuedOn: today, Left: left})
}

func (b *Book) purposeOf(serial string) string {
	for _, e := range b.Entries {
		if e.Serial == serial && (e.Op == OpIssue) {
			return NameKey(e.Purpose)
		}
	}
	return ""
}

func (b *Book) activeTC(studentID string) *Status {
	for _, s := range b.Statuses() {
		if s.Kind == KindTC && s.Op == OpIssue && s.StudentID == studentID && s.Active() {
			return s
		}
	}
	return nil
}

// blocking is the active original that stops a second one being issued.
func (b *Book) blocking(statuses map[string]*Status, info KindInfo, r IssueRequest) *Status {
	if !info.OnePerStudent && (!info.PerYear || info.NeedsPurpose) {
		return nil
	}
	for _, s := range statuses {
		if s.Op == OpIssue && s.Kind == r.Kind && s.StudentID == r.StudentID && s.Active() && (!info.PerYear || s.Scope == r.SchoolYear) {
			return s
		}
	}
	return nil
}

// Issue records a new original.
func (b *Book) Issue(r IssueRequest, now time.Time) (Entry, error) {
	doc, err := b.Prepare(r, now)
	if err != nil {
		return Entry{}, err
	}
	info, _ := KindOf(r.Kind)
	scope := ""
	if info.PerYear && ((info.Code != KindBonafide && info.Code != KindGoodMoral) || b.activeTC(r.StudentID) == nil) {
		scope = strings.TrimSpace(r.SchoolYear)
	}
	event := ""
	if r.Kind == KindTC {
		event, _ = ParseDate(r.LeavingDate)
	}
	return b.append(Entry{Op: OpIssue, Serial: doc.Serial, Ref: strings.ToUpper(tidy(r.Supersedes)), Kind: r.Kind, StudentID: r.StudentID,
		Scope: scope, EventDate: event, Reason: tidy(r.Reason), By: tidy(r.By), Purpose: tidy(r.Purpose), Confirmed: tidy(r.ConfirmedBy), Doc: &doc}, now)
}

func (b *Book) target(serial string) (*Status, error) {
	serial = strings.ToUpper(strings.TrimSpace(serial))
	st, ok := b.Statuses()[serial]
	if !ok {
		return nil, fmt.Errorf("%q is not in the register", serial)
	}
	return st, nil
}

func (b *Book) docOf(serial string) *Doc {
	for _, e := range b.Entries {
		if e.Serial == serial && (e.Op == OpIssue || e.Op == OpDuplicate) {
			return e.Doc
		}
	}
	return nil
}

// Duplicate issues a marked duplicate of an original that was lost or
// destroyed. It reproduces the original exactly — not the master as it stands
// today — under the original's number with a /D suffix.
func (b *Book) Duplicate(serial, reason, by string, now time.Time) (Entry, error) {
	st, err := b.target(serial)
	if err != nil {
		return Entry{}, err
	}
	if st.Op != OpIssue {
		return Entry{}, fmt.Errorf("%s is itself a duplicate; issue another duplicate of %s", st.Serial, st.Of)
	}
	if !st.Active() {
		return Entry{}, fmt.Errorf("%s is %s; a duplicate of it would put a withdrawn document back in circulation", st.Serial, st.State())
	}
	if err := need(reason, "the reason the original cannot be used"); err != nil {
		return Entry{}, err
	}
	if err := need(by, "the name of the person issuing it"); err != nil {
		return Entry{}, err
	}
	doc := *b.docOf(st.Serial)
	n := len(st.Duplicates) + 1
	doc.Serial = st.Serial + "/D" + strconv.Itoa(n)
	doc.Banner = "DUPLICATE " + strconv.Itoa(n) + " of " + st.Serial + ", issued on " + LongDate(now.Format("2006-01-02")) +
		" in place of the original (" + tidy(reason) + "). The content is the original's, as issued on " + LongDate(st.IssuedOn) + "."
	return b.append(Entry{Op: OpDuplicate, Serial: doc.Serial, Ref: st.Serial, Kind: st.Kind, StudentID: st.StudentID, Scope: st.Scope,
		Reason: tidy(reason), By: tidy(by), Doc: &doc}, now)
}

// Reprint records one more print of a document in force, and returns its
// print number. The print is drawn from the frozen document.
func (b *Book) Reprint(serial, reason, by string, now time.Time) (int, error) {
	st, err := b.target(serial)
	if err != nil {
		return 0, err
	}
	if !st.Active() {
		return 0, fmt.Errorf("%s is %s and cannot be reprinted", st.Serial, st.State())
	}
	if orig, ok := b.Statuses()[st.Of]; st.Op == OpDuplicate && ok && !orig.Active() {
		return 0, fmt.Errorf("%s is a duplicate of %s, which is %s", st.Serial, orig.Serial, orig.State())
	}
	if err := need(reason, "the reason for the reprint"); err != nil {
		return 0, err
	}
	if err := need(by, "the name of the person reprinting it"); err != nil {
		return 0, err
	}
	if _, err := b.append(Entry{Op: OpReprint, Serial: st.Serial, Kind: st.Kind, StudentID: st.StudentID, Scope: st.Scope, Reason: tidy(reason), By: tidy(by)}, now); err != nil {
		return 0, err
	}
	return st.Prints + 1, nil
}

// Cancel withdraws a document. The entry stays; its number is never reused.
func (b *Book) Cancel(serial, reason, by string, now time.Time) (Entry, error) {
	st, err := b.target(serial)
	if err != nil {
		return Entry{}, err
	}
	if !st.Active() {
		return Entry{}, fmt.Errorf("%s is already %s", st.Serial, st.State())
	}
	if err := need(reason, "the reason for cancelling"); err != nil {
		return Entry{}, err
	}
	if err := need(by, "the name of the person cancelling it"); err != nil {
		return Entry{}, err
	}
	return b.append(Entry{Op: OpCancel, Serial: st.Serial, Kind: st.Kind, StudentID: st.StudentID, Scope: st.Scope, Reason: tidy(reason), By: tidy(by)}, now)
}

// MarkPublished records the office's own statement that a transfer
// certificate was put on the school website on a date. The tool does not
// publish anything and cannot see the website: this is a note, not a check.
func (b *Book) MarkPublished(serial, date, by string, now time.Time) (Entry, error) {
	st, err := b.target(serial)
	if err != nil {
		return Entry{}, err
	}
	if st.Kind != KindTC {
		return Entry{}, errors.New("only transfer certificates are published on the school website")
	}
	if !st.Active() {
		return Entry{}, fmt.Errorf("%s is %s", st.Serial, st.State())
	}
	if st.Published != "" {
		return Entry{}, fmt.Errorf("%s is already marked as put on the website on %s", st.Serial, st.Published)
	}
	d, err := ParseDate(date)
	if err != nil {
		return Entry{}, err
	}
	today := now.Format("2006-01-02")
	if d == "" || d > today || d < st.IssuedOn {
		return Entry{}, fmt.Errorf("the website date must be between the issue date %s and today %s", st.IssuedOn, today)
	}
	if err := need(by, "the name of the person who put it on the website"); err != nil {
		return Entry{}, err
	}
	return b.append(Entry{Op: OpPublish, Serial: st.Serial, Kind: st.Kind, StudentID: st.StudentID, EventDate: d, By: tidy(by)}, now)
}

// Print is a document drawn for one recorded print.
type Print struct {
	Doc    Doc    `json:"doc"`
	Status Status `json:"status"`
	Number int    `json:"number"`
}

// PrintOf returns a document for print number n, which must be one the
// register recorded (1 is the issue itself).
func (b *Book) PrintOf(serial string, n int) (Print, error) {
	st, err := b.target(serial)
	if err != nil {
		return Print{}, err
	}
	if n < 1 || n > st.Prints {
		return Print{}, fmt.Errorf("print %d of %s is not in the register (it has %d); record a reprint first", n, st.Serial, st.Prints)
	}
	return Print{*b.docOf(st.Serial), *st, n}, nil
}

// VerifyOutcome is the answer to "is this paper ours?".
type VerifyOutcome string

const (
	VerifyMatch      VerifyOutcome = "matches"
	VerifyMismatch   VerifyOutcome = "does-not-match"
	VerifyUnknown    VerifyOutcome = "not-in-register"
	VerifyUnreadable VerifyOutcome = "unreadable"
	VerifyDamaged    VerifyOutcome = "register-damaged"
)

// VerifyResult carries the verdict, the document's state and the record itself,
// so the registrar compares the paper with it line by line.
type VerifyResult struct {
	Outcome  VerifyOutcome `json:"outcome"`
	Headline string        `json:"headline"`
	Detail   string        `json:"detail"`
	Serial   string        `json:"serial"`
	Status   *Status       `json:"status"`
	Doc      *Doc          `json:"doc"`
}

var hexOnly = regexp.MustCompile(`^[0-9a-f]+$`)

// ParseVerify reads what was scanned or typed: the QR text "SRO1 <serial>
// <digest>", or a serial and its printed check code, "TC-2026-0007 3FA2-91C0-77DE".
func ParseVerify(raw string) (serial, code string, err error) {
	parts := strings.Fields(raw)
	if len(parts) > 0 && strings.EqualFold(parts[0], "SRO1") {
		parts = parts[1:]
	}
	if len(parts) < 2 {
		return "", "", errors.New("give the serial and the check code printed beside it, or scan the QR")
	}
	serial = strings.ToUpper(parts[0])
	code = strings.ToLower(strings.ReplaceAll(strings.Join(parts[1:], ""), "-", ""))
	if !hexOnly.MatchString(code) || (len(code) != 12 && len(code) != 64) {
		return "", "", fmt.Errorf("the check code %q should be 12 characters like 3FA2-91C0-77DE (letters A to F and digits)", strings.Join(parts[1:], " "))
	}
	return serial, code, nil
}

// Verify checks a presented serial and code against the register. A serial
// that is not in the register is reported as exactly that, never as valid, and
// a match says only that the paper's code matches the record: the registrar
// still compares the printed content with the record shown.
func (b *Book) Verify(raw string) VerifyResult {
	serial, code, err := ParseVerify(raw)
	if err != nil {
		return VerifyResult{Outcome: VerifyUnreadable, Headline: "Nothing could be checked.", Detail: err.Error()}
	}
	st, ok := b.Statuses()[serial]
	if !ok {
		return VerifyResult{Outcome: VerifyUnknown, Serial: serial, Headline: "Serial " + serial + " is NOT in this register.",
			Detail: "This office never recorded a document with that number in this data file. Treat the paper as unconfirmed: check the number was read correctly, and whether it was issued from another register."}
	}
	doc := b.docOf(serial)
	res := VerifyResult{Serial: serial, Status: st, Doc: doc}
	chain := VerifyChain(b.Entries)
	if !chain.OK || doc == nil || doc.Digest() != st.Digest {
		res.Outcome, res.Headline = VerifyDamaged, "The register itself is damaged, so this paper cannot be confirmed."
		res.Detail = "The data file has been altered outside the tool: " + chain.Problem + " Restore it from a backup before answering anyone."
		return res
	}
	if !strings.HasPrefix(st.Digest, code) {
		res.Outcome, res.Headline = VerifyMismatch, "The check code does NOT match the record of "+serial+"."
		res.Detail = "The serial exists, but the code on the paper belongs to different content. The paper may have been altered or the code misread. The record as issued is shown below."
		return res
	}
	res.Outcome = VerifyMatch
	res.Headline = "The code matches " + serial + ", which is " + st.State() + "."
	res.Detail = "This says the paper carries the right code for this serial; it does not prove the paper's text is unaltered. Compare every line of the paper with the record below."
	if !st.Active() {
		res.Headline = "The code matches " + serial + ", but it is " + strings.ToUpper(st.State()) + "."
		res.Detail = "Do not accept this paper as in force. " + res.Detail
	}
	return res
}
