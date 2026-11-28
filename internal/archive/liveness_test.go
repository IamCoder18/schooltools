package archive

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IamCoder18/schooltools/internal/content"
)

// TestRunMarksRemovedTopicRetainedAndClears verifies the core liveness
// promise: a topic that disappears from the TOC is marked removed but keeps
// its blobs, and reappearing clears the mark.
func TestRunMarksRemovedTopicRetainedAndClears(t *testing.T) {
	f := newFakeD2L(t)
	f.courses = []d2lCourse{{OrgUnitId: json.Number("1001"), Name: "Math", Code: "MAT", IsActive: true}}
	f.tocs["1001"] = content.TocResponse{Modules: []content.TocModule{{ModuleId: 1, Topics: []content.TocTopic{
		{TopicId: 5001, Title: "Keep", LastModifiedDate: "2026-01-01T00:00:00Z"},
		{TopicId: 5002, Title: "Gone", LastModifiedDate: "2026-01-01T00:00:00Z"},
	}}}}
	f.topics[5001] = map[string]any{"TopicId": 5001, "Title": "Keep"}
	f.topics[5002] = map[string]any{"TopicId": 5002, "Title": "Gone"}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	dir := t.TempDir()
	jar := newJar(t)

	res, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if res.RemovedTopics != 0 {
		t.Fatalf("first run RemovedTopics=%d, want 0", res.RemovedTopics)
	}
	ci, _ := LoadCourseIndex(dir, "1001")
	goneBlob := ci.Topics[5002].Current
	if goneBlob == "" {
		t.Fatalf("topic 5002 has no current blob after first run")
	}

	// Second pass: 5002 is gone from the TOC.
	f2 := newFakeD2L(t)
	f2.courses = f.courses
	f2.tocs["1001"] = content.TocResponse{Modules: []content.TocModule{{ModuleId: 1, Topics: []content.TocTopic{
		{TopicId: 5001, Title: "Keep", LastModifiedDate: "2026-01-01T00:00:00Z"},
	}}}}
	f2.topics[5001] = f.topics[5001]
	srv.Config.Handler = f2.handler()

	res2, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if res2.RemovedTopics != 1 {
		t.Errorf("second run RemovedTopics=%d, want 1", res2.RemovedTopics)
	}
	ci2, _ := LoadCourseIndex(dir, "1001")
	if ci2.Topics[5002].RemovedAt.IsZero() {
		t.Errorf("topic 5002 was not marked removed")
	}
	if _, err := os.Stat(filepath.Join(dir, blobsDirName, goneBlob+blobExt)); err != nil {
		t.Errorf("removed topic's blob was deleted: %v", err)
	}

	// Third pass: 5002 reappears; the mark clears.
	f3 := newFakeD2L(t)
	f3.courses = f.courses
	f3.tocs["1001"] = f.tocs["1001"]
	f3.topics[5001] = f.topics[5001]
	f3.topics[5002] = f.topics[5002]
	srv.Config.Handler = f3.handler()

	res3, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if res3.RemovedTopics != 0 {
		t.Errorf("third run RemovedTopics=%d, want 0", res3.RemovedTopics)
	}
	ci3, _ := LoadCourseIndex(dir, "1001")
	if !ci3.Topics[5002].RemovedAt.IsZero() {
		t.Errorf("topic 5002 RemovedAt not cleared after reappearing")
	}
}

// TestRunFullPassMarksRemovedCourse verifies a course missing from
// manageCourses on a full pass is marked removed (in both indexes) but kept.
func TestRunFullPassMarksRemovedCourse(t *testing.T) {
	f := newFakeD2L(t)
	f.courses = []d2lCourse{{OrgUnitId: json.Number("1001"), Name: "Math", Code: "MAT", IsActive: true}}
	f.tocs["1001"] = content.TocResponse{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	dir := t.TempDir()
	jar := newJar(t)

	if _, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL}); err != nil {
		t.Fatalf("first run: %v", err)
	}

	// Second full pass: manageCourses returns nothing.
	f2 := newFakeD2L(t)
	srv.Config.Handler = f2.handler()
	res, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if res.RemovedCourses != 1 {
		t.Errorf("RemovedCourses=%d, want 1", res.RemovedCourses)
	}
	idx, _ := LoadIndex(dir)
	if idx.Courses["1001"].RemovedAt.IsZero() {
		t.Errorf("global index did not mark course 1001 removed")
	}
	ci, _ := LoadCourseIndex(dir, "1001")
	if ci.RemovedAt.IsZero() {
		t.Errorf("per-course index did not mark course 1001 removed")
	}
	if _, err := os.Stat(filepath.Join(dir, coursesDirName, "1001")); err != nil {
		t.Errorf("removed course directory was deleted: %v", err)
	}
}

// TestRunScopedPassDoesNotMarkRemovedCourse ensures an out-of-scope course is
// never treated as deleted.
func TestRunScopedPassDoesNotMarkRemovedCourse(t *testing.T) {
	f := newFakeD2L(t)
	f.courses = []d2lCourse{
		{OrgUnitId: json.Number("1001"), Name: "A", Code: "A", IsActive: true},
		{OrgUnitId: json.Number("1002"), Name: "B", Code: "B", IsActive: true},
	}
	f.tocs["1001"] = content.TocResponse{}
	f.tocs["1002"] = content.TocResponse{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	dir := t.TempDir()
	jar := newJar(t)

	if _, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL}); err != nil {
		t.Fatalf("first run: %v", err)
	}

	// Scoped pass touches only 1001.
	if _, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL, CourseIDs: []string{"1001"}}); err != nil {
		t.Fatalf("scoped run: %v", err)
	}
	idx, _ := LoadIndex(dir)
	if !idx.Courses["1002"].RemovedAt.IsZero() {
		t.Errorf("scoped pass marked out-of-scope course 1002 removed")
	}
}

// TestRunCourseGoneDoesNotAbort verifies a TOC 404 marks the course removed
// and the pass continues with the remaining courses.
func TestRunCourseGoneDoesNotAbort(t *testing.T) {
	f := newFakeD2L(t)
	f.courses = []d2lCourse{
		{OrgUnitId: json.Number("1001"), Name: "Here", Code: "H", IsActive: true},
		{OrgUnitId: json.Number("1002"), Name: "Gone", Code: "G", IsActive: true},
	}
	// Only 1001 has a TOC; 1002's TOC 404s.
	f.tocs["1001"] = content.TocResponse{Modules: []content.TocModule{{ModuleId: 1, Topics: []content.TocTopic{
		{TopicId: 5001, Title: "Here", LastModifiedDate: "2026-01-01T00:00:00Z"},
	}}}}
	f.topics[5001] = map[string]any{"TopicId": 5001, "Title": "Here"}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	dir := t.TempDir()
	jar := newJar(t)

	res, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("run aborted on a deleted course: %v", err)
	}
	if res.RemovedCourses != 1 {
		t.Errorf("RemovedCourses=%d, want 1", res.RemovedCourses)
	}
	if res.TopicsFetched != 1 {
		t.Errorf("TopicsFetched=%d, want 1 (the live course must still be archived)", res.TopicsFetched)
	}
	idx, _ := LoadIndex(dir)
	if idx.Courses["1002"].RemovedAt.IsZero() {
		t.Errorf("course 1002 not marked removed after TOC 404")
	}
}

// TestTopicVersionsPathsAndExistence verifies the enriched revision view:
// absolute paths, existence, and the current marker.
func TestTopicVersionsPathsAndExistence(t *testing.T) {
	f := newFakeD2L(t)
	f.courses = []d2lCourse{{OrgUnitId: json.Number("7777"), Name: "Lab", Code: "LAB", IsActive: true}}
	urlStr := "/content/enforced/7777-T1/notes.pdf"
	f.tocs["7777"] = content.TocResponse{Modules: []content.TocModule{{ModuleId: 1, Topics: []content.TocTopic{
		{TopicId: 9001, Title: "Notes", LastModifiedDate: "2026-03-01T00:00:00Z", TypeIdentifier: "File", Url: &urlStr},
	}}}}
	f.topics[9001] = map[string]any{"TopicId": 9001, "Title": "Notes", "TypeIdentifier": "File", "Url": urlStr}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	dir := t.TempDir()
	jar := newJar(t)
	f.bodyHandler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("PDF-body"))
	}
	srv.Config.Handler = f.handler()

	if _, err := Run(Options{Root: dir, Jar: jar, BaseURL: srv.URL, DownloadFiles: true}); err != nil {
		t.Fatalf("run: %v", err)
	}
	ci, _ := LoadCourseIndex(dir, "7777")
	ti := ci.Topics[9001]

	views := TopicVersions(dir, ti)
	if len(views) != 2 {
		t.Fatalf("TopicVersions len=%d, want 2", len(views))
	}
	var meta, body *VersionView
	for i := range views {
		switch views[i].Kind {
		case "metadata":
			meta = &views[i]
		case "body":
			body = &views[i]
		}
	}
	if meta == nil || body == nil {
		t.Fatalf("missing metadata or body view: %+v", views)
	}
	if !meta.Current || meta.Path != MetadataBlobPath(dir, ti.Current) || !meta.Exists {
		t.Errorf("metadata view wrong: %+v", meta)
	}
	if !body.Current || body.Path != BodyPath(dir, ti.CurrentBody) || !body.Exists {
		t.Errorf("body view wrong: %+v", body)
	}

	// Delete both blobs; the records remain but report exists=false.
	if err := os.Remove(meta.Path); err != nil {
		t.Fatalf("remove meta blob: %v", err)
	}
	if err := os.Remove(body.Path); err != nil {
		t.Fatalf("remove body blob: %v", err)
	}
	views = TopicVersions(dir, ti)
	for _, v := range views {
		if v.Exists {
			t.Errorf("revision %s reports exists=true after deletion", v.ID)
		}
	}
}

// TestSearchStateFilter verifies the active/removed search filter.
func TestSearchStateFilter(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	idx := &Index{Version: SchemaVersion, Courses: map[string]*IndexEntry{
		"1": {OrgUnitId: "1"},
	}}
	if err := SaveIndex(dir, idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
	ci := &CourseIndex{
		CourseID: "1",
		Topics: map[int]*TopicIndex{
			1: {TopicID: 1, Title: "live", Type: "File"},
			2: {TopicID: 2, Title: "gone", Type: "File", RemovedAt: now},
		},
	}
	if err := SaveCourseIndex(dir, "1", ci); err != nil {
		t.Fatalf("SaveCourseIndex: %v", err)
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if hits := store.Search(SearchQuery{State: "removed"}); len(hits) != 1 || hits[0].TopicID != 2 {
		t.Errorf("removed filter = %+v, want topic 2", hits)
	}
	if hits := store.Search(SearchQuery{State: "active"}); len(hits) != 1 || hits[0].TopicID != 1 {
		t.Errorf("active filter = %+v, want topic 1", hits)
	}
	if hits := store.Search(SearchQuery{}); len(hits) != 2 {
		t.Errorf("no filter = %d hits, want 2", len(hits))
	}
}
