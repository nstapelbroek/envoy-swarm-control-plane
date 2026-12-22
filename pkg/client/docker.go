package client

import docker "github.com/moby/moby/client"

func NewDockerClient() *docker.Client {
	c, err := docker.New(docker.FromEnv, docker.WithUserAgent("Envoy Swarm Control Plane"))
	if err != nil {
		panic(err)
	}

	return c
}
