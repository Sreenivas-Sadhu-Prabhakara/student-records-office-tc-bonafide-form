package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/student-records-office-tc-bonafide-form/internal/records"
)

type harness struct {
	t    *testing.T
	srv  *httptest.Server
	path string
	now  time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, path: filepath.Join(t.TempDir(), "book.json"), now: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)}
	store, err := OpenStore(h.path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s, err := NewServer(store, ui, func() time.Time { h.now = h.now.Add(time.Minute); return h.now })
	if err != nil {
		t.Fatal(err)
	}
	h.srv = httptest.NewServer(s)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) do(method, path, body string) (int, map[string]any, string) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, string(raw)
}

func (h *harness) ok(method, path, body string) map[string]any {
	h.t.Helper()
	code, out, raw := h.do(method, path, body)
	if code != http.StatusOK {
		h.t.Fatalf("%s %s: %d %s", method, path, code, raw)
	}
	return out
}

func (h *harness) setUp() {
	h.ok("PUT", "/api/school", `{"country":"IN","name":"Example School","head":"R. Iyer","registrar":"M. Das","cbse":true}`)
	h.ok("POST", "/api/student", `{"student":{"firstName":"Asha","lastName":"Rao","dob":"2012-08-15","admissionNo":"A-1","admittedOn":"2018-06-04"}}`)
	h.ok("PUT", "/api/year", `{"studentId":"S1","year":{"schoolYear":"2025-2026","level":"Class 8","scheme":"two-terms","subjects":[{"name":"English","periods":["70","80"],"final":"75"}],"daysOfSchool":200,"daysPresent":190}}`)
}

const tcBody = `{"kind":"tc","studentId":"S1","by":"M. Das","applicationDate":"2026-12-20","leavingDate":"2026-12-18","leavingReason":"moved","promotion":"Yes","conduct":"Good"}`

func TestIssuePrintAndVerifyOverHTTP(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	prep := h.ok("POST", "/api/prepare", tcBody)
	if prep["doc"].(map[string]any)["serial"] != "TC-2026-0001" {
		t.Fatalf("preview %v", prep)
	}
	state := h.ok("GET", "/api/state", "")
	if len(state["register"].([]any)) != 0 {
		t.Fatal("a preview was recorded")
	}
	issued := h.ok("POST", "/api/issue", tcBody)
	serial, check := issued["serial"].(string), issued["checkCode"].(string)
	if code, out, _ := h.do("POST", "/api/issue", tcBody); code != http.StatusBadRequest || !strings.Contains(out["error"].(string), "already in force") {
		t.Fatalf("second original: %d %v", code, out)
	}
	_, _, page := h.do("GET", "/doc?serial="+serial+"&print=1", "")
	for _, want := range []string{"Transfer Certificate", "Fifteenth August Two Thousand Twelve", check, "<svg", "not a reproduction of the prescribed form"} {
		if !strings.Contains(page, want) {
			t.Errorf("print page lacks %q", want)
		}
	}
	if strings.Contains(page, "style=") {
		t.Error("the print page carries an inline style the CSP would block")
	}
	if code, _, _ := h.do("GET", "/doc?serial="+serial+"&print=2", ""); code != http.StatusNotFound {
		t.Fatalf("an unrecorded reprint was served: %d", code)
	}
	re := h.ok("POST", "/api/action", `{"op":"reprint","serial":"`+serial+`","reason":"jam","by":"M. Das"}`)
	if re["print"].(float64) != 2 {
		t.Fatalf("%v", re)
	}
	if _, _, p2 := h.do("GET", "/doc?serial="+serial+"&print=2", ""); !strings.Contains(p2, "Print 2: a reprint recorded") {
		t.Fatal("reprint not marked")
	}
	v := h.ok("GET", "/api/verify?code="+strings.ReplaceAll(serial+" "+check, " ", "%20"), "")
	if v["outcome"] != "matches" {
		t.Fatalf("verify %v", v)
	}
	v = h.ok("GET", "/api/verify?code=TC-2026-0042%20"+check, "")
	if v["outcome"] != "not-in-register" || v["doc"] != nil {
		t.Fatalf("unknown serial %v", v)
	}
	h.ok("POST", "/api/action", `{"op":"cancel","serial":"`+serial+`","reason":"wrong","by":"R. Iyer"}`)
	_, _, p1 := h.do("GET", "/doc?serial="+serial+"&print=1", "")
	if !strings.Contains(p1, "WITHDRAWN") {
		t.Fatal("a cancelled document printed without the withdrawn mark")
	}
	// it survives a restart
	store, err := OpenStore(h.path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	store.Read(func(b *records.Book) { n = len(b.Entries) })
	if n != 3 {
		t.Fatalf("%d entries after reopening", n)
	}
}

func TestConfirmFlowAndCSV(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	code, out, _ := h.do("POST", "/api/student", `{"student":{"firstName":"asha","lastName":"RAO","dob":"2012-08-15"}}`)
	if code != http.StatusConflict || out["confirm"] == nil {
		t.Fatalf("look-alike: %d %v", code, out)
	}
	h.ok("POST", "/api/issue", tcBody)
	code, out, _ = h.do("PUT", "/api/student", `{"student":{"id":"S1","firstName":"Asha","lastName":"Rao","dob":"2012-08-16","admissionNo":"A-1","admittedOn":"2018-06-04"}}`)
	items, _ := out["confirm"].(map[string]any)["items"].([]any)
	if code != http.StatusConflict || len(items) != 1 || !strings.HasPrefix(items[0].(string), "TC-2026-0001") {
		t.Fatalf("stale documents not named: %d %v", code, out)
	}
	h.ok("PUT", "/api/student", `{"student":{"id":"S1","firstName":"=HYPERLINK(1)","lastName":"Rao","dob":"2012-08-16","admissionNo":"A-1","admittedOn":"2018-06-04"},"confirm":true}`)
	h.ok("POST", "/api/issue", `{"kind":"bonafide","studentId":"S1","by":"M. Das","purpose":"=cmd"}`)
	_, _, csv := h.do("GET", "/api/register.csv", "")
	if !strings.Contains(csv, ",'=cmd,") || strings.Contains(csv, ",=") {
		t.Fatalf("a formula reached the CSV:\n%s", csv)
	}
	if code, _, _ := h.do("POST", "/api/action", `{"op":"delete","serial":"TC-2026-0001"}`); code != http.StatusBadRequest {
		t.Fatal("an unknown register operation was accepted")
	}
}

func TestRequestsFromElsewhereAreRefused(t *testing.T) {
	h := newHarness(t)
	req, _ := http.NewRequest("GET", h.srv.URL+"/api/state", nil)
	req.Host = "attacker.example"
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("a foreign Host was answered: %d", res.StatusCode)
	}
	req, _ = http.NewRequest("PUT", h.srv.URL+"/api/school", strings.NewReader(`{"country":"IN","name":"x"}`))
	req.Header.Set("Content-Type", "text/plain")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == http.StatusOK {
		t.Fatal("a text/plain post, which any web page can send, was accepted")
	}
	if code, _, _ := h.do("GET", "/", ""); code != http.StatusOK {
		t.Fatal("the interface is not served")
	}
}
