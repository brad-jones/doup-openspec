package src

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/containerd/errdefs/pkg/errhttp"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
)

// PullEventKind says what a PullEvent reports.
type PullEventKind int

const (
	// PullStarted is sent once, before the pull is requested.
	PullStarted PullEventKind = iota + 1
	// PullProgress is sent as a part is downloaded, with how many bytes are Done of Total (0 when unknown).
	PullProgress
	// PullPartDone is sent once for each part, when it is complete.
	PullPartDone
	// PullEnded is sent once, when the pull is over, with its Err when it failed.
	PullEnded
)

// PullEvent is how an image pull is going, see DockerOptions.PullProgress.
type PullEvent struct {
	Image string
	// Part numbers a downloaded part within its pull, empty for PullStarted & PullEnded.
	Part        string
	Kind        PullEventKind
	Done, Total int64
	Err         error
}

// pullPart is one downloaded part of a pull.
type pullPart struct {
	number     string
	done       bool
	cur, total int64
}

// streamError is an error a pull's stream reported, classified by the status code it carried.
type streamError struct {
	err   *jsonstream.Error
	class error
}

func (e *streamError) Error() string        { return e.err.Error() }
func (e *streamError) Unwrap() error        { return e.err }
func (e *streamError) Is(target error) bool { return errors.Is(e.class, target) }

// classifyStreamError classifies a stream's error as the docker client does, leaving uncoded ones unclassified.
func classifyStreamError(e *jsonstream.Error) error {
	code := e.Code
	if code == 0 || (code >= http.StatusOK && code < http.StatusBadRequest) {
		return e
	}
	class := errhttp.ToNative(code)
	if cerrdefs.IsUnknown(class) {
		switch {
		case code >= http.StatusBadRequest && code < http.StatusInternalServerError:
			class = cerrdefs.ErrInvalidArgument
		case code >= http.StatusInternalServerError && code < 600:
			class = cerrdefs.ErrInternal
		default:
			class = cerrdefs.ErrUnknown
		}
	}
	return &streamError{err: e, class: class}
}

// report tells the listener, if there is one.
func (s *dockerStrategy) report(event PullEvent) {
	if s.pullProgress != nil {
		s.pullProgress(event)
	}
}

func (s *dockerStrategy) pull(ctx context.Context, image string) (err error) {
	s.report(PullEvent{Image: image, Kind: PullStarted})
	defer func() {
		if err != nil {
			err = &ImagePullError{Image: image, Err: err}
		}
		s.report(PullEvent{Image: image, Kind: PullEnded, Err: err})
	}()
	response, err := s.client.ImagePull(ctx, image, client.ImagePullOptions{RegistryAuth: s.registryAuth(ctx, image)})
	if err != nil {
		return err
	}
	defer func() { _ = response.Close() }()
	return s.followPull(ctx, image, response)
}

// followPull reports the parts of a pull as its stream says they are downloaded, & fails with the stream's error.
func (s *dockerStrategy) followPull(ctx context.Context, image string, response client.ImagePullResponse) error {
	var parts []*pullPart
	byID := map[string]*pullPart{}
	cached := map[string]bool{}

	part := func(id string) *pullPart {
		p, ok := byID[id]
		if !ok {
			p = &pullPart{number: strconv.Itoa(len(parts) + 1)}
			byID[id] = p
			parts = append(parts, p)
		}
		return p
	}
	complete := func(p *pullPart) {
		if p.done {
			return
		}
		p.done = true
		s.report(PullEvent{Image: image, Part: p.number, Kind: PullPartDone, Done: p.doneBytes(), Total: p.total})
	}

	for message, err := range response.JSONMessages(ctx) {
		if err != nil {
			return err
		}
		if message.Error != nil {
			return classifyStreamError(message.Error)
		}
		if message.ID == "" || cached[message.ID] {
			continue
		}
		switch message.Status {
		case "Already exists":
			cached[message.ID] = true
		case "Downloading":
			p := part(message.ID)
			if p.done {
				continue
			}
			if message.Progress != nil {
				if message.Progress.Current > 0 {
					p.cur = message.Progress.Current
				}
				if message.Progress.Total > 0 {
					p.total = message.Progress.Total
				}
			}
			s.report(PullEvent{Image: image, Part: p.number, Kind: PullProgress, Done: p.cur, Total: p.total})
		case "Download complete", "Pull complete":
			complete(part(message.ID))
		}
	}
	for _, p := range parts {
		complete(p)
	}
	return nil
}

// doneBytes is how many bytes a completed part has: all of them when the size is known.
func (p *pullPart) doneBytes() int64 {
	if p.total > 0 {
		return p.total
	}
	return p.cur
}
