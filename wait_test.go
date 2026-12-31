package stash

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func jobIn(status, more string) string {
	return `{"data":{"findJob":{"id":"7","status":"` + status + `","description":"Scanning"` + more + `}}}`
}

func TestWaitJobFollowsItToTheEnd(t *testing.T) {
	capt := &capture{}
	_, c := server(t, capt.handler(jobIn("READY", ""), jobIn("RUNNING", `,"progress":0.5`), jobIn("STOPPING", ""), jobIn("FINISHED", "")))
	var seen []JobStatus
	job, err := c.WaitJob(context.Background(), "7", time.Millisecond, func(j Job) { seen = append(seen, j.Status) })
	if err != nil || job.Status != JobFinished {
		t.Fatalf("WaitJob = %+v, %v", job, err)
	}
	if len(seen) != 4 || seen[1] != JobRunning || seen[3] != JobFinished {
		t.Errorf("progress saw %v", seen)
	}
	if capt.reqs[0].Variables["input"].(map[string]any)["id"] != "7" {
		t.Errorf("asked for %v", capt.reqs[0].Variables)
	}
}

func TestWaitJobEndings(t *testing.T) {
	for name, tc := range map[string]struct {
		bodies []string
		check  func(*Job, error) bool
	}{
		"failed": {[]string{jobIn("FAILED", `,"error":"disk full"`)}, func(j *Job, err error) bool {
			var e *JobError
			return errors.As(err, &e) && e.Job.Status == JobFailed && j != nil && strings.Contains(err.Error(), "disk full")
		}},
		"cancelled": {[]string{jobIn("RUNNING", ""), jobIn("CANCELLED", "")}, func(j *Job, err error) bool {
			var e *JobError
			return errors.As(err, &e) && j.Status == JobCancelled
		}},
		"gone while running": {[]string{jobIn("RUNNING", ""), `{"data":{"findJob":null}}`}, func(j *Job, err error) bool {
			return errors.Is(err, ErrJobLost) && j != nil && j.Status == JobRunning
		}},
		"never seen": {[]string{`{"data":{"findJob":null}}`}, func(j *Job, err error) bool {
			return errors.Is(err, ErrJobLost) && j == nil
		}},
		"refused": {[]string{`{"errors":[{"message":"no such thing"}]}`}, func(_ *Job, err error) bool {
			var e *APIError
			return errors.As(err, &e)
		}},
	} {
		_, c := server(t, (&capture{}).handler(tc.bodies...))
		if job, err := c.WaitJob(context.Background(), "7", time.Millisecond, nil); !tc.check(job, err) {
			t.Errorf("%s: %+v, %v", name, job, err)
		}
	}
	if _, err := NewClient("http://unused.test").WaitJob(context.Background(), "", 0, nil); err == nil {
		t.Error("an empty id was waited for")
	}
}

func TestWaitJobRidesOutABusyServer(t *testing.T) {
	n := 0
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		if n++; n == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		status := "RUNNING"
		if n > 2 {
			status = "FINISHED"
		}
		_, _ = io.WriteString(w, jobIn(status, ""))
	})
	if job, err := c.WaitJob(context.Background(), "7", time.Millisecond, nil); err != nil || job.Status != JobFinished {
		t.Errorf("WaitJob = %+v, %v", job, err)
	}
}

func TestWaitJobStopsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, c := server(t, reply(jobIn("RUNNING", "")))
	job, err := c.WaitJob(ctx, "7", time.Hour, func(Job) { cancel() })
	if !errors.Is(err, context.Canceled) || job == nil {
		t.Errorf("WaitJob = %+v, %v", job, err)
	}
}

// Stash counts its jobs from 1 again after a restart.
func TestWaitJobNoticesAnotherJobWithItsID(t *testing.T) {
	_, c := server(t, (&capture{}).handler(jobIn("RUNNING", `,"addTime":"2026-01-02T10:00:00Z"`), jobIn("FINISHED", `,"addTime":"2026-01-02T10:05:00Z"`)))
	looks := 0
	job, err := c.WaitJob(context.Background(), "7", time.Millisecond, func(Job) { looks++ })
	if !errors.Is(err, ErrJobLost) || job == nil || job.Status != JobRunning || looks != 1 {
		t.Errorf("WaitJob = %+v, %v after %d looks", job, err, looks)
	}
}

func TestWaitJobRidesOutARestart(t *testing.T) {
	n := 0
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		if n++; n == 2 {
			panic(http.ErrAbortHandler) // hangs up
		}
		_, _ = io.WriteString(w, map[bool]string{true: jobIn("RUNNING", ""), false: `{"data":{"findJob":null}}`}[n == 1])
	})
	if job, err := c.WaitJob(context.Background(), "7", time.Millisecond, nil); !errors.Is(err, ErrJobLost) || job == nil {
		t.Errorf("WaitJob = %+v, %v", job, err)
	}
	// With nothing seen yet it is a wrong address.
	srv, c := server(t, reply(""))
	srv.Close()
	start := time.Now()
	if _, err := c.WaitJob(context.Background(), "7", time.Millisecond, nil); err == nil || time.Since(start) > 10*time.Second {
		t.Errorf("no server: %v after %v", err, time.Since(start))
	}
}

// The time allowed runs from the first failure, not from the last answer.
func TestWaitJobGraceWithALongPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := 0
		c := NewClient("http://stash.test", WithHTTPClient(&http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			code, body := http.StatusOK, jobIn("RUNNING", "")
			if n++; n == 2 {
				code, body = http.StatusServiceUnavailable, ""
			} else if n > 2 {
				body = jobIn("FINISHED", "")
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}))
		if job, err := c.WaitJob(context.Background(), "7", 10*time.Minute, nil); err != nil || job.Status != JobFinished {
			t.Errorf("WaitJob = %+v, %v", job, err)
		}
	})
}
