package watcher

import (
	"context"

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

func (s SwarmEvent) Start(ctx context.Context, dispatchChannel chan snapshot.UpdateReason) {
	stream := s.client.Events(ctx, docker.EventsListOptions{
		Filters: make(docker.Filters).Add("type", "service"),
	})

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
			s.Start(ctx, dispatchChannel) // Auto recover on errors @see github.com/docker/engine/docker/events.go:19
		}
	}
}
