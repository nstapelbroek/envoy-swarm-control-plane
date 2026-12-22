package swarm

import (
	"context"
	"errors"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/swarm"

	"github.com/envoyproxy/go-control-plane/pkg/cache/types"
	docker "github.com/moby/moby/client"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/client"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/logger"
	"github.com/nstapelbroek/envoy-swarm-control-plane/pkg/provider/swarm/converting"
)

// ADSProvider will convert swarm service definitions and labels into cluster, listener and route configuration for Envoy
type ADSProvider struct {
	ingressNetwork  string // the network name/id where our envoy communicates with services
	dockerClient    docker.APIClient
	listenerBuilder *ListenerProvider
	logger          logger.Logger
}

func NewADSProvider(ingressNetwork string, builder *ListenerProvider, log logger.Logger) *ADSProvider {
	return &ADSProvider{
		dockerClient:    client.NewDockerClient(),
		listenerBuilder: builder,
		ingressNetwork:  ingressNetwork,
		logger:          log,
	}
}

func (s *ADSProvider) Provide(ctx context.Context) (clusters, listeners []types.Resource, err error) {
	clusters, vhosts, err := s.provideClustersAndVhosts(ctx)
	if err != nil {
		s.logger.Errorf("Failed creating clusters and vhost configurations")
		return nil, nil, err
	}

	listeners, err = s.listenerBuilder.ProvideListeners(vhosts)
	if err != nil {
		s.logger.Errorf("Failed converting the vhosts into a listener configuration")
		return nil, nil, err
	}

	return clusters, listeners, nil
}

// provideClustersAndVhosts will break down swarm service definitions into clusters, endpoints and vhosts
func (s *ADSProvider) provideClustersAndVhosts(ctx context.Context) (clusters []types.Resource, vhosts *converting.VhostCollection, err error) {
	// Make sure we have up-to-date info about our ingress network
	ingress, err := s.getIngressNetwork(ctx)
	if err != nil {
		return clusters, vhosts, err
	}

	// Although introspecting by network makes more sense, I prefer debug output why we skipped a specific service
	list, err := s.dockerClient.ServiceList(ctx, docker.ServiceListOptions{})
	if err != nil {
		return clusters, vhosts, err
	}
	services := list.Items

	vhosts = converting.NewVhostCollection()
	for i := range services {
		service := &services[i]
		log := s.logger.WithFields(logger.Fields{"swarm-service-name": service.Spec.Name})

		labels := converting.ParseServiceLabels(service.Spec.Labels)
		if err = labels.Validate(); err != nil {
			log.Debugf("skipping service because labels are invalid: %s", err.Error())
			continue
		}

		// Prevent confusion by filtering out services that are not properly connected
		// DNS requests will return empty responses if a service is not connected to the shared ingress network
		if !inIngressNetwork(service, &ingress) {
			log.Warnf("service is not connected to the ingress network, stopping processing")
			continue
		}

		cluster, err := converting.ServiceToCluster(service, labels)
		if err != nil {
			log.Warnf("skipped generating CDS for service because %s", err.Error())
			continue
		}

		err = vhosts.AddService(cluster.Name, labels)
		if err != nil {
			log.Warnf("skipped creating vhost for service because %s", err.Error())
			continue
		}

		clusters = append(clusters, cluster)
	}

	return clusters, vhosts, nil
}

func (s *ADSProvider) getIngressNetwork(ctx context.Context) (network.Inspect, error) {
	res, err := s.dockerClient.NetworkInspect(ctx, s.ingressNetwork, docker.NetworkInspectOptions{})
	if err != nil {
		return network.Inspect{}, err
	}

	if res.Network.Scope != "swarm" {
		return res.Network, errors.New("the provided ingress network is not scoped for the entire cluster (swarm)")
	}

	return res.Network, nil
}

func inIngressNetwork(service *swarm.Service, ingress *network.Inspect) bool {
	for _, vip := range service.Endpoint.VirtualIPs {
		if vip.NetworkID == ingress.ID {
			return true
		}
	}

	return false
}
