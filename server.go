package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/student-records-office-tc-bonafide-form/internal/qr"
	"github.com/sreenivas-sadhu-prabhakara/student-records-office-tc-bonafide-form/internal/records"
)

const maxBodyBytes = 2 << 20

// Server wires the local interface, the JSON API and the print page over one
// Store. Everything is same-origin and nothing leaves the machine.
type Server struct {
	store *Store
	ui    fs.FS
	page  *template.Template
	now   func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. now is the clock every entry is stamped with.
func NewServer(store *Store, ui fs.FS, now func() time.Time) (*Server, error) {
	page, err := template.New("doc.html").Funcs(template.FuncMap{"longdate": records.LongDate, "inc": func(i int) int { return i + 1 }}).ParseFS(templateFiles, "templates/doc.html")
	if err != nil {
		return nil, fmt.Errorf("could not read the print template: %w", err)
	}
	s := &Server{store: store, ui: ui, page: page, now: now, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /doc", s.handleDoc)
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/suggest", s.handleSuggest)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/register.csv", s.handleCSV)
	s.mux.HandleFunc("PUT /api/school", s.handleSchool)
	s.mux.HandleFunc("POST /api/student", s.handleAddStudent)
	s.mux.HandleFunc("PUT /api/student", s.handleUpdateStudent)
	s.mux.HandleFunc("DELETE /api/student", s.handleRemoveStudent)
	s.mux.HandleFunc("PUT /api/year", s.handlePutYear)
	s.mux.HandleFunc("DELETE /api/year", s.handleRemoveYear)
	s.mux.HandleFunc("POST /api/prepare", s.handlePrepare)
	s.mux.HandleFunc("POST /api/issue", s.handleIssue)
	s.mux.HandleFunc("POST /api/action", s.handleAction)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	// No login: refuse any Host but loopback, so a page elsewhere cannot reach
	// the records through a rebinding DNS name.
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" && host != "[::1]" {
		http.Error(w, "this tool answers only on the loopback address", http.StatusMisdirectedRequest)
		return
	}
	s.mux.ServeHTTP(w, r)
}

type stateResponse struct {
	Today    string                `json:"today"`
	DataFile string                `json:"dataFile"`
	School   records.School        `json:"school"`
	Kinds    []records.KindInfo    `json:"kinds"`
	Schemes  []records.SchemeInfo  `json:"schemes"`
	Students []records.Student     `json:"students"`
	Register []records.Status      `json:"register"`
	Chain    records.ChainResult   `json:"chain"`
	Layout   string                `json:"layoutNote"`
	Suggest  map[string]suggestion `json:"suggest"`
}

type suggestion struct {
	records.Suggestion
	Matches bool `json:"matches"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.now().Format("2006-01-02"), DataFile: s.store.Path(), Schemes: records.Schemes(),
		Layout: records.LayoutNote, Kinds: []records.KindInfo{}, Suggest: map[string]suggestion{}}
	s.store.Read(func(b *records.Book) {
		out.School = b.School
		out.Students = append([]records.Student{}, b.Students...)
		out.Register = b.List()
		out.Chain = records.VerifyChain(b.Entries)
		if k := records.Kinds(b.School.Country); k != nil {
			out.Kinds = k
		}
		for _, st := range b.Students {
			for _, y := range st.Years {
				if sg, ok := records.Suggest(b.School.Country, y.SchoolYear, y.Level); ok {
					out.Suggest[st.ID+" "+y.SchoolYear] = suggestion{sg, sg.Scheme == y.Scheme && sg.Descriptive == y.Descriptive}
				}
			}
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	var country string
	s.store.Read(func(b *records.Book) { country = b.School.Country })
	sg, ok := records.Suggest(country, r.URL.Query().Get("year"), r.URL.Query().Get("level"))
	writeJSON(w, http.StatusOK, map[string]any{"known": ok, "suggestion": sg})
}

func (s *Server) handleSchool(w http.ResponseWriter, r *http.Request) {
	var in records.School
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(b *records.Book) (any, error) {
		if err := b.SetSchool(in); err != nil {
			return nil, err
		}
		return b.School, nil
	})
}

type studentRequest struct {
	Student records.Student `json:"student"`
	Confirm bool            `json:"confirm"`
}

func (s *Server) handleAddStudent(w http.ResponseWriter, r *http.Request) {
	var in studentRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(b *records.Book) (any, error) { return b.AddStudent(in.Student, in.Confirm) })
}

func (s *Server) handleUpdateStudent(w http.ResponseWriter, r *http.Request) {
	var in studentRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(b *records.Book) (any, error) { return b.UpdateStudent(in.Student, in.Confirm, s.now()) })
}

func (s *Server) handleRemoveStudent(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.write(w, func(b *records.Book) (any, error) { return map[string]string{"removed": id}, b.RemoveStudent(id) })
}

type yearRequest struct {
	StudentID string             `json:"studentId"`
	Year      records.YearRecord `json:"year"`
	Confirm   bool               `json:"confirm"`
}

func (s *Server) handlePutYear(w http.ResponseWriter, r *http.Request) {
	var in yearRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(b *records.Book) (any, error) { return b.PutYear(in.StudentID, in.Year, in.Confirm, s.now()) })
}

func (s *Server) handleRemoveYear(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.write(w, func(b *records.Book) (any, error) {
		return map[string]string{"removed": q.Get("schoolYear")}, b.RemoveYear(q.Get("studentId"), q.Get("schoolYear"), s.now())
	})
}

type preparedResponse struct {
	Doc records.Doc `json:"doc"`
}

func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	var in records.IssueRequest
	if !decode(w, r, &in) {
		return
	}
	var doc records.Doc
	var err error
	s.store.Read(func(b *records.Book) { doc, err = b.Prepare(in, s.now()) })
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preparedResponse{Doc: doc})
}

func (s *Server) handleIssue(w http.ResponseWriter, r *http.Request) {
	var in records.IssueRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(b *records.Book) (any, error) {
		e, err := b.Issue(in, s.now())
		return map[string]any{"serial": e.Serial, "print": 1, "checkCode": records.CheckCode(e.Digest)}, err
	})
}

type actionRequest struct {
	Op     string `json:"op"`
	Serial string `json:"serial"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	Date   string `json:"date"`
}

// handleAction records a duplicate, reprint, cancellation or website note.
func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	var in actionRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(b *records.Book) (any, error) {
		now := s.now()
		switch in.Op {
		case records.OpDuplicate:
			e, err := b.Duplicate(in.Serial, in.Reason, in.By, now)
			return map[string]any{"serial": e.Serial, "print": 1}, err
		case records.OpReprint:
			n, err := b.Reprint(in.Serial, in.Reason, in.By, now)
			return map[string]any{"serial": strings.ToUpper(strings.TrimSpace(in.Serial)), "print": n}, err
		case records.OpCancel:
			e, err := b.Cancel(in.Serial, in.Reason, in.By, now)
			return map[string]any{"serial": e.Serial}, err
		case records.OpPublish:
			e, err := b.MarkPublished(in.Serial, in.Date, in.By, now)
			return map[string]any{"serial": e.Serial}, err
		}
		return nil, fmt.Errorf("%q is not something the register records", in.Op)
	})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out records.VerifyResult
	s.store.Read(func(b *records.Book) { out = b.Verify(r.URL.Query().Get("code")) })
	writeJSON(w, http.StatusOK, out)
}

// csvCell stops a spreadsheet from running a value as a formula.
func csvCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *Server) handleCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="issuance-register.csv"`)
	out := csv.NewWriter(w)
	_ = out.Write([]string{"seq", "recorded_at", "operation", "serial", "refers_to", "kind", "student_id", "student_name", "school_year", "date_stated", "reason", "by", "purpose", "check_code", "entry_hash"})
	s.store.Read(func(b *records.Book) {
		names := map[string]string{}
		for _, st := range b.Statuses() {
			names[st.StudentID] = st.StudentName
		}
		for _, e := range b.Entries {
			row := []string{strconv.Itoa(e.Seq), e.RecordedAt, e.Op, e.Serial, e.Ref, string(e.Kind), e.StudentID, names[e.StudentID], e.Scope, e.EventDate, e.Reason, e.By, e.Purpose, records.CheckCode(e.Digest), e.Hash}
			for i := range row {
				row[i] = csvCell(row[i])
			}
			_ = out.Write(row)
		}
	})
	out.Flush()
}

type docPage struct {
	Doc       records.Doc
	Status    records.Status
	Print     int
	CheckCode string
	QR        template.HTML
	Error     string
	Withdrawn bool
	Prepared  string
}

// handleDoc draws one recorded print of a document from its frozen snapshot.
func (s *Server) handleDoc(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	n, _ := strconv.Atoi(q.Get("print"))
	if n == 0 {
		n = 1
	}
	var p records.Print
	var err error
	s.store.Read(func(b *records.Book) { p, err = b.PrintOf(q.Get("serial"), n) })
	page := docPage{Print: n}
	status := http.StatusOK
	if err != nil {
		page.Error, status = err.Error(), http.StatusNotFound
	} else {
		page.Doc, page.Status, page.CheckCode = p.Doc, p.Status, records.CheckCode(p.Status.Digest)
		page.Withdrawn = !p.Status.Active()
		code, qerr := qr.Encode(records.QRText(p.Doc.Serial, p.Status.Digest))
		if qerr == nil {
			// the SVG is built by our own encoder from hex and the serial; it carries no user markup
			page.QR = template.HTML(code.SVG())
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = s.page.Execute(w, page)
}

// write runs a change through the store and answers with its result.
func (s *Server) write(w http.ResponseWriter, fn func(b *records.Book) (any, error)) {
	var out any
	err := s.store.Write(func(b *records.Book) error {
		var err error
		out, err = fn(b)
		return err
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func writeFailure(w http.ResponseWriter, err error) {
	var ce *records.ConfirmError
	if errors.As(err, &ce) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": ce.Message, "confirm": ce})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	// A form on another site can post text/plain without asking; it cannot post JSON.
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "send JSON"})
		return false
	}
	d := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not read the request: " + err.Error()})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
