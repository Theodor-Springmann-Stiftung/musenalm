package controllers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/exports"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func TestExportsDownloadSupportsResumableRangeRequestsWithoutGzip(t *testing.T) {
	testApp, err := tests.NewTestApp()
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	defer testApp.Cleanup()

	exportsCol := core.NewBaseCollection(dbmodels.EXPORTS_TABLE)
	exportsCol.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.EXPORT_NAME_FIELD},
		&core.TextField{Name: dbmodels.EXPORT_FILENAME_FIELD},
		&core.TextField{Name: dbmodels.EXPORT_STATUS_FIELD},
	)
	if err := testApp.Save(exportsCol); err != nil {
		t.Fatalf("save exports collection: %v", err)
	}

	exportDir, err := exports.ExportDir(testApp)
	if err != nil {
		t.Fatalf("ExportDir: %v", err)
	}

	filename := "2026-12-09-MUSENALM-FILES-test.zip"
	payload := bytes.Repeat([]byte("0123456789ABCDEF"), 128) // 2048 bytes
	if err := os.WriteFile(filepath.Join(exportDir, filename), payload, 0o600); err != nil {
		t.Fatalf("write export file: %v", err)
	}

	record := core.NewRecord(exportsCol)
	record.Set(dbmodels.EXPORT_NAME_FIELD, "Dateien-Backup")
	record.Set(dbmodels.EXPORT_FILENAME_FIELD, filename)
	record.Set(dbmodels.EXPORT_STATUS_FIELD, dbmodels.EXPORT_STATUS_COMPLETE)
	if err := testApp.Save(record); err != nil {
		t.Fatalf("save export record: %v", err)
	}

	r := router.NewRouter(func(w http.ResponseWriter, req *http.Request) (*core.RequestEvent, router.EventCleanupFunc) {
		e := &core.RequestEvent{
			App: testApp,
			Event: router.Event{
				Request:  req,
				Response: w,
			},
		}
		return e, nil
	})
	// Mirror global app/pb.go gzip middleware binding.
	r.Bind(apis.Gzip())

	ctrl := &ExportsAdmin{}
	rg := r.Group(URL_EXPORTS_ADMIN)
	rg.GET(URL_EXPORTS_DOWNLOAD+"{id}", ctrl.downloadHandler(testApp)).Unbind(apis.DefaultGzipMiddlewareId)

	mux, err := r.BuildMux()
	if err != nil {
		t.Fatalf("BuildMux: %v", err)
	}

	downloadURL := URL_EXPORTS_ADMIN + URL_EXPORTS_DOWNLOAD + record.Id

	// 1. HEAD request with Accept-Encoding: gzip must advertise ranges, length, and ETag without gzip.
	headReq := httptest.NewRequest(http.MethodHead, downloadURL, nil)
	headReq.Header.Set("Accept-Encoding", "gzip, deflate")
	headRec := httptest.NewRecorder()
	mux.ServeHTTP(headRec, headReq)

	if headRec.Code != http.StatusOK {
		t.Fatalf("HEAD status: got %d, want 200", headRec.Code)
	}
	if got := headRec.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("HEAD Accept-Ranges: got %q, want %q", got, "bytes")
	}
	if got := headRec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("HEAD Content-Encoding: got %q, want empty", got)
	}
	if got := headRec.Header().Get("Content-Length"); got != strconv.Itoa(len(payload)) {
		t.Fatalf("HEAD Content-Length: got %q, want %d", got, len(payload))
	}
	etag := headRec.Header().Get("ETag")
	if etag == "" || !strings.HasPrefix(etag, "\"") {
		t.Fatalf("HEAD ETag: expected strong quoted ETag, got %q", etag)
	}
	if got := headRec.Header().Get("Cache-Control"); !strings.Contains(got, "no-transform") {
		t.Fatalf("HEAD Cache-Control: expected no-transform, got %q", got)
	}
	if got := headRec.Header().Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("HEAD X-Accel-Buffering: got %q, want %q", got, "no")
	}
	if headRec.Body.Len() != 0 {
		t.Fatalf("HEAD body: expected 0 bytes, got %d", headRec.Body.Len())
	}

	// 2. Full GET with Accept-Encoding: gzip must return raw bytes and exact Content-Length.
	fullReq := httptest.NewRequest(http.MethodGet, downloadURL, nil)
	fullReq.Header.Set("Accept-Encoding", "gzip")
	fullRec := httptest.NewRecorder()
	mux.ServeHTTP(fullRec, fullReq)

	if fullRec.Code != http.StatusOK {
		t.Fatalf("full GET status: got %d, want 200", fullRec.Code)
	}
	if got := fullRec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("full GET Content-Encoding: got %q, want empty", got)
	}
	if got := fullRec.Header().Get("Content-Length"); got != strconv.Itoa(len(payload)) {
		t.Fatalf("full GET Content-Length: got %q, want %d", got, len(payload))
	}
	if !bytes.Equal(fullRec.Body.Bytes(), payload) {
		t.Fatalf("full GET body mismatch: got %d bytes, want %d", fullRec.Body.Len(), len(payload))
	}

	// 3. Partial Range GET (resuming mid-file) with matching If-Range returns 206 Partial Content.
	rangeReq := httptest.NewRequest(http.MethodGet, downloadURL, nil)
	rangeReq.Header.Set("Accept-Encoding", "gzip")
	rangeReq.Header.Set("Range", "bytes=100-199")
	rangeReq.Header.Set("If-Range", etag)
	rangeRec := httptest.NewRecorder()
	mux.ServeHTTP(rangeRec, rangeReq)

	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("range GET status: got %d, want 206", rangeRec.Code)
	}
	if got := rangeRec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("range GET Content-Encoding: got %q, want empty", got)
	}
	if got := rangeRec.Header().Get("Content-Range"); got != "bytes 100-199/2048" {
		t.Fatalf("range GET Content-Range: got %q, want %q", got, "bytes 100-199/2048")
	}
	if got := rangeRec.Header().Get("Content-Length"); got != "100" {
		t.Fatalf("range GET Content-Length: got %q, want 100", got)
	}
	if !bytes.Equal(rangeRec.Body.Bytes(), payload[100:200]) {
		t.Fatalf("range GET body mismatch")
	}

	// 4. Open-ended resume Range GET (bytes=1500-) returns remainder of file.
	resumeReq := httptest.NewRequest(http.MethodGet, downloadURL, nil)
	resumeReq.Header.Set("Range", "bytes=1500-")
	resumeReq.Header.Set("If-Range", etag)
	resumeRec := httptest.NewRecorder()
	mux.ServeHTTP(resumeRec, resumeReq)

	if resumeRec.Code != http.StatusPartialContent {
		t.Fatalf("resume GET status: got %d, want 206", resumeRec.Code)
	}
	if !bytes.Equal(resumeRec.Body.Bytes(), payload[1500:]) {
		t.Fatalf("resume GET body mismatch: got %d bytes, want %d", resumeRec.Body.Len(), len(payload)-1500)
	}

	// 5. Mismatched If-Range restarts cleanly with 200 OK and full file.
	staleReq := httptest.NewRequest(http.MethodGet, downloadURL, nil)
	staleReq.Header.Set("Range", "bytes=100-199")
	staleReq.Header.Set("If-Range", "\"stale-etag\"")
	staleRec := httptest.NewRecorder()
	mux.ServeHTTP(staleRec, staleReq)

	if staleRec.Code != http.StatusOK {
		t.Fatalf("stale If-Range status: got %d, want 200", staleRec.Code)
	}
	if !bytes.Equal(staleRec.Body.Bytes(), payload) {
		t.Fatalf("stale If-Range body mismatch")
	}

	// 6. Unsatisfiable Range returns 416 Range Not Satisfiable.
	invalidReq := httptest.NewRequest(http.MethodGet, downloadURL, nil)
	invalidReq.Header.Set("Range", "bytes=999999-")
	invalidRec := httptest.NewRecorder()
	mux.ServeHTTP(invalidRec, invalidReq)

	if invalidRec.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("invalid Range status: got %d, want 416", invalidRec.Code)
	}
}
