package watcher

import (
	"context"
	"errors"
	"testing"
	"time"

	docker "github.com/moby/moby/client"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/logger"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/snapshot"
	"github.com/stretchr/testify/assert"
)

type testLogger struct{}

func (testLogger) Debugf(string, ...interface{})            {}
func (testLogger) Infof(string, ...interface{})             {}
func (testLogger) Warnf(string, ...interface{})             {}
func (testLogger) Errorf(string, ...interface{})            {}
func (testLogger) Fatalf(string, ...interface{})            {}
func (testLogger) Panicf(string, ...interface{})            {}
func (l testLogger) WithFields(logger.Fields) logger.Logger { return l }

// failingEvents returns a stream that errors immediately and cancels ctx on the given attempt
type failingEvents struct {
	docker.APIClient
	calls    int
	cancelOn int
	cancel   context.CancelFunc
}

func (f *failingEvents) Events(context.Context, docker.EventsListOptions) docker.EventsResult {
	f.calls++
	if f.calls == f.cancelOn {
		f.cancel()
	}
	errs := make(chan error, 1)
	errs <- errors.New("docker went away")
	return docker.EventsResult{Err: errs}
}

func TestStartReconnectsUntilContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	fake := &failingEvents{cancelOn: 2, cancel: cancel}
	done := make(chan struct{})

	go func() {
		SwarmEvent{client: fake, logger: testLogger{}}.Start(ctx, make(chan snapshot.UpdateReason, 1))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return after the context was cancelled")
	}
	assert.Equal(t, 2, fake.calls)
}
