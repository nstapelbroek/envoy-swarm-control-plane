package watcher

import (
	"context"
	"time"

	docker "github.com/moby/moby/client"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/client"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/logger"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/snapshot"
)

type SwarmEvent struct {
	client docker.APIClient
	logger logger.Logger
}

func ForSwarmEvent(log logger.Logger) *SwarmEvent {
	return &SwarmEvent{client: client.NewDockerClient(), logger: log}
}

// Start keeps a docker event stream open until ctx is cancelled, reconnecting when the stream errors
func (s SwarmEvent) Start(ctx context.Context, dispatchChannel chan snapshot.UpdateReason) {
	for {
		stream := s.client.Events(ctx, docker.EventsListOptions{
			Filters: make(docker.Filters).Add("type", "service"),
		})
		s.consume(stream, dispatchChannel)

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second): // ponytail: fixed retry delay, use backoff if reconnect logs get noisy
		}
	}
}

// consume forwards service events until the stream reports an error
func (s SwarmEvent) consume(stream docker.EventsResult, dispatchChannel chan snapshot.UpdateReason) {
	for {
		select {
		case event := <-stream.Messages:
			s.logger.WithFields(logger.Fields{"type": event.Type, "action": event.Action}).Debugf("received service event from docker")
			if event.Action == "create" { // new services result in a created and updated event. Prevent unnecessary cycles
				continue
			}
			snapshot.RequestUpdate(dispatchChannel, "a swarm service changed")
		case err := <-stream.Err:
			s.logger.Errorf(err.Error())
			return
		}
	}
}
