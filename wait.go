package stash

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// ErrJobLost says a job left Stash's queue before it was seen to end: Stash
// restarted, or ten later jobs ended since the last look. A restart begins the ids
// anew, so the id may already be that of another job.
var ErrJobLost = errors.New("stash: job lost, was the server restarted?")

// JobError is a job that failed or was cancelled.
type JobError struct{ Job Job }

func (e *JobError) Error() string {
	msg := "no reason given"
	if e.Job.Error != nil && *e.Job.Error != "" {
		msg = *e.Job.Error
	}
	return fmt.Sprintf("stash: job %s (%s) %s: %s", e.Job.ID, e.Job.Description, e.Job.Status, msg)
}

// waitGrace is how long WaitJob rides out a server that does not answer.
const waitGrace = 2 * time.Minute

// WaitJob looks at a job every poll (one second if not positive) until it ends,
// and passes what it sees to progress, which may be nil. A job that failed or
// was cancelled gives a [*JobError], one that is gone [ErrJobLost]. Errors that
// [IsRetryable] accepts are ridden out for two minutes, and so is a lost connection
// once the job was seen. Ending ctx stops the
// wait, not the job; see [Client.StopJob]. The job returned is the last one
// seen, nil if none was.
func (c *Client) WaitJob(ctx context.Context, id string, poll time.Duration, progress func(Job)) (*Job, error) {
	if id == "" {
		return nil, errors.New("stash: waiting for a job: no id")
	}
	if poll <= 0 {
		poll = time.Second
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	var last *Job
	var failing time.Time // since when, zero while Stash answers
	for {
		job, found, err := c.FindJob(ctx, id)
		switch {
		case ctx.Err() != nil && err != nil:
			return last, ctx.Err()
		case err != nil:
			if !IsRetryable(err) && (last == nil || !isDisconnect(err)) {
				return last, err
			}
			if failing.IsZero() {
				failing = time.Now()
			} else if time.Since(failing) > waitGrace {
				return last, err
			}
		case !found, last != nil && job.AddTime != last.AddTime:
			return last, fmt.Errorf("%w (job %s)", ErrJobLost, id)
		default:
			last, failing = job, time.Time{}
			if progress != nil {
				progress(*job)
			}
			if job.Status == JobFinished {
				return job, nil
			}
			if job.Status.Done() {
				return job, &JobError{Job: *job}
			}
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-t.C:
		}
	}
}

// isDisconnect reports a connection refused or cut off, as while Stash restarts.
func isDisconnect(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
