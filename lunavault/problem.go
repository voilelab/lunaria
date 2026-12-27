package lunavault

import (
	"errors"
	"fmt"

	"github.com/voilelab/lunaria/util/mdnote"
)

// ProblemCode 是診斷類別，供畫面決定如何處理。
type ProblemCode string

const (
	ProblemUnreadable      ProblemCode = "unreadable"
	ProblemInvalidNote     ProblemCode = "invalid_note"
	ProblemNewerSchema     ProblemCode = "newer_schema"
	ProblemMissingID       ProblemCode = "missing_id"
	ProblemMissingField    ProblemCode = "missing_field"
	ProblemInvalidField    ProblemCode = "invalid_field"
	ProblemDuplicateID     ProblemCode = "duplicate_id"
	ProblemDuplicateBlock  ProblemCode = "duplicate_block"
	ProblemInvalidStep     ProblemCode = "invalid_step"
	ProblemSummaryMismatch ProblemCode = "summary_mismatch"
)

// Problem 是一項診斷。有問題的檔案不會被改動。
type Problem struct {
	Path    string      `json:"path"`
	Code    ProblemCode `json:"code"`
	Message string      `json:"message"`
}

// reader 讀取筆記，把格式問題收集起來而不中斷。
type reader struct {
	note     *mdnote.Note
	path     string
	problems []Problem
}

func (r *reader) add(code ProblemCode, format string, args ...any) {
	r.problems = append(r.problems, Problem{r.path, code, fmt.Sprintf(format, args...)})
}

func field[T any](r *reader, get func(string) (T, error), key string) T {
	v, err := get(key)
	if err != nil {
		r.add(ProblemInvalidField, "%v", err)
	}
	return v
}

func (r *reader) str(key string) string     { return field(r, r.note.String, key) }
func (r *reader) list(key string) []string  { return field(r, r.note.Strings, key) }
func (r *reader) boolean(key string) *bool  { return field(r, r.note.Bool, key) }
func (r *reader) integer(key string) *int   { return field(r, r.note.Int, key) }
func (r *reader) number(key string) float64 { return deref(field(r, r.note.Float, key), 0) }

// section 讀取 H2 段落，重複時記錄診斷。
func (r *reader) section(title string) (mdnote.Section, bool) {
	s, err := r.note.Section(2, title)
	if err != nil {
		if errors.Is(err, mdnote.ErrDuplicateSection) {
			r.add(ProblemDuplicateBlock, "段落「%s」重複", title)
		}
		return s, false
	}
	return s, true
}

func (r *reader) text(title string) string {
	if s, ok := r.section(title); ok {
		return r.note.Text(s)
	}
	return ""
}

func (r *reader) table(title string) *mdnote.Table {
	if s, ok := r.section(title); ok {
		return r.note.Table(s)
	}
	return nil
}

func (r *reader) require(keys ...string) {
	for _, k := range keys {
		if !r.note.Has(k) {
			r.add(ProblemMissingField, "缺少 %s", k)
		}
	}
}

func deref[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
