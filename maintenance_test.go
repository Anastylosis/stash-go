package stash

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMigrateSendsTheBackupPath(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"migrate":"7","findJob":{"id":"7","status":"FINISHED"}}}`))
	defer srv.Close()

	err := NewClient(srv.URL).Migrate(context.Background(), `C:\Users\me\.stash\pre-migration.sqlite`)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if got := sentInput(t, capt.reqs[0])["backupPath"]; got != `C:\Users\me\.stash\pre-migration.sqlite` {
		t.Errorf("backupPath = %v", got)
	}
}

// migrateServer answers the mutation with job 7, then each findJob with the
// next of jobs, repeating the last.
func migrateServer(t *testing.T, jobs ...string) *Client {
	t.Helper()
	old := migratePoll
	migratePoll = time.Millisecond
	t.Cleanup(func() { migratePoll = old })
	n := 0
	_, c := server(t, func(w http.ResponseWriter, r *http.Request) {
		var req graphqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Query, "migrate(") {
			_, _ = io.WriteString(w, `{"data":{"migrate":"7"}}`)
			return
		}
		job := jobs[min(n, len(jobs)-1)]
		n++
		if job == "500" {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"findJob":`+job+`}}`)
	})
	return c
}

func TestMigrateWaitsForTheJob(t *testing.T) {
	const running, finished = `{"id":"7","status":"RUNNING"}`, `{"id":"7","status":"FINISHED"}`
	for name, tc := range map[string]struct {
		jobs []string
		want string // in the error; empty for success
	}{
		"success":           {[]string{running, "500", running, finished}, ""},
		"failure":           {[]string{running, `{"id":"7","status":"FAILED","error":"disk full"}`}, "disk full"},
		"cancelled":         {[]string{`{"id":"7","status":"CANCELLED"}`}, "CANCELLED"},
		"forgotten":         {[]string{"null"}, "result is unknown"},
		"server gone quiet": {[]string{"500"}, "may still be running"},
	} {
		t.Run(name, func(t *testing.T) {
			err := migrateServer(t, tc.jobs...).Migrate(context.Background(), "")
			if tc.want == "" && err != nil {
				t.Fatalf("Migrate: %v", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestMigrateStopsWaitingWithItsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err := migrateServer(t, `{"id":"7","status":"RUNNING"}`).Migrate(ctx, "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline", err)
	}
}

// The field is required, so an empty path goes on the wire.
func TestMigrateWithoutABackupStillSendsTheField(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"migrate":"7","findJob":{"id":"7","status":"FINISHED"}}}`))
	defer srv.Close()

	if err := NewClient(srv.URL).Migrate(context.Background(), ""); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	in := sentInput(t, capt.reqs[0])
	if v, present := in["backupPath"]; !present || v != "" {
		t.Errorf("backupPath = %v (present=%v), want a present empty string", v, present)
	}
}

func TestMigrateBlobsPassesDeleteOld(t *testing.T) {
	for _, want := range []bool{true, false} {
		capt := &capture{}
		srv := httptest.NewServer(capt.handler(`{"data":{"migrateBlobs":"4321"}}`))

		id, err := NewClient(srv.URL).MigrateBlobs(context.Background(), want)
		if err != nil {
			t.Fatalf("MigrateBlobs: %v", err)
		}
		if id != "4321" {
			t.Errorf("job id = %q", id)
		}
		if got := sentInput(t, capt.reqs[0])["deleteOld"]; got != want {
			t.Errorf("deleteOld = %v, want %v", got, want)
		}
		srv.Close()
	}
}

func TestMigrateSceneScreenshotsPassesBothFlags(t *testing.T) {
	capt := &capture{}
	srv := httptest.NewServer(capt.handler(`{"data":{"migrateSceneScreenshots":"9"}}`))
	defer srv.Close()

	_, err := NewClient(srv.URL).MigrateSceneScreenshots(context.Background(),
		ScreenshotMigration{DeleteFiles: true, OverwriteExisting: false})
	if err != nil {
		t.Fatalf("MigrateSceneScreenshots: %v", err)
	}
	in := sentInput(t, capt.reqs[0])
	if in["deleteFiles"] != true || in["overwriteExisting"] != false {
		t.Errorf("input = %v", in)
	}
}

// The two mutations that take no input at all still answer with a job id.
func TestInputlessJobsReturnTheirID(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		run  func(*Client) (string, error)
	}{
		{"MigrateHashNaming", `{"data":{"migrateHashNaming":"11"}}`,
			func(c *Client) (string, error) { return c.MigrateHashNaming(context.Background()) }},
		{"DownloadFFMpeg", `{"data":{"downloadFFMpeg":"12"}}`,
			func(c *Client) (string, error) { return c.DownloadFFMpeg(context.Background()) }},
		{"OptimiseDatabase", `{"data":{"optimiseDatabase":"13"}}`,
			func(c *Client) (string, error) { return c.OptimiseDatabase(context.Background()) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			capt := &capture{}
			srv := httptest.NewServer(capt.handler(tc.body))
			defer srv.Close()

			id, err := tc.run(NewClient(srv.URL))
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if id == "" {
				t.Errorf("%s returned no job id", tc.name)
			}
			if capt.reqs[0].Variables != nil {
				t.Errorf("%s sent variables: %v", tc.name, capt.reqs[0].Variables)
			}
		})
	}
}

// anonymiseServer stubs the mutation and the download route the URL it
// returns points at.
func anonymiseServer(t *testing.T, payload string) (*Client, *capture) {
	t.Helper()
	capt := &capture{}
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/graphql", func(w http.ResponseWriter, r *http.Request) {
		var req graphqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		capt.reqs = append(capt.reqs, req)
		body := `{"data":{"anonymiseDatabase":null}}`
		if in := sentInput(t, req); in["download"] == true {
			body = `{"data":{"anonymiseDatabase":"` + base + `/downloads/xyz/anonymous.sqlite"}}`
		}
		_, _ = io.WriteString(w, body)
	})
	mux.HandleFunc("/downloads/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, payload)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL
	return NewClient(srv.URL), capt
}

func TestAnonymiseDatabaseOnTheServerSucceedsWithoutAPath(t *testing.T) {
	c, capt := anonymiseServer(t, "")
	path, err := c.AnonymiseDatabase(context.Background())
	if err != nil {
		t.Fatalf("AnonymiseDatabase: %v", err)
	}
	if path != "" {
		t.Errorf("path = %q", path)
	}
	if got := sentInput(t, capt.reqs[0])["download"]; got != false {
		t.Errorf("download = %v, want false", got)
	}
}

func TestDownloadAnonymisedDatabaseStreamsToWriter(t *testing.T) {
	const payload = "SQLite format 3\x00...no names in here..."
	c, capt := anonymiseServer(t, payload)

	var buf bytes.Buffer
	name, n, err := c.DownloadAnonymisedDatabase(context.Background(), &buf)
	if err != nil {
		t.Fatalf("DownloadAnonymisedDatabase: %v", err)
	}
	if buf.String() != payload || n != int64(len(payload)) {
		t.Errorf("wrote %d bytes: %q", n, buf.String())
	}
	if name != "anonymous.sqlite" {
		t.Errorf("name = %q", name)
	}
	if got := sentInput(t, capt.reqs[0])["download"]; got != true {
		t.Errorf("download = %v, want true", got)
	}
}

// As for a backup: without a link there is nothing to download.
func TestDownloadAnonymisedDatabaseReportsAnEmptyAnswer(t *testing.T) {
	for _, body := range []string{`{"data":{"anonymiseDatabase":null}}`, `{"data":{"anonymiseDatabase":""}}`} {
		_, c := server(t, reply(body))
		_, _, err := c.DownloadAnonymisedDatabase(context.Background(), io.Discard)
		if err == nil {
			t.Fatalf("DownloadAnonymisedDatabase(%s) = nil error", body)
		}
		if !strings.Contains(err.Error(), "no anonymised database") {
			t.Errorf("error = %q", err)
		}
	}
}
