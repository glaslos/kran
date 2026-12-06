package recreate

import (
	"maps"
	"slices"
	"testing"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

func TestFromInspect_basic(t *testing.T) {
	in := types.ContainerJSON{
		ContainerJSONBase: &types.ContainerJSONBase{
			Name: "/web",
			HostConfig: &container.HostConfig{
				NetworkMode: "bridge",
			},
		},
		Config: &container.Config{
			Image: "nginx:old",
			Env:   []string{"FOO=bar"},
		},
		NetworkSettings: &types.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{
				"bridge": {
					Aliases: []string{"web"},
				},
			},
		},
	}

	p, err := FromInspect(in, "nginx:new")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "web" {
		t.Fatalf("name %q", p.Name)
	}
	if p.Config.Image != "nginx:new" {
		t.Fatalf("image %q", p.Config.Image)
	}
	if p.NetworkingConfig == nil || p.NetworkingConfig.EndpointsConfig["bridge"] == nil {
		t.Fatal("expected bridge endpoint")
	}
}

func TestFromInspect_containerNetworkMode_rejected(t *testing.T) {
	in := types.ContainerJSON{
		ContainerJSONBase: &types.ContainerJSONBase{
			Name: "/x",
			HostConfig: &container.HostConfig{
				NetworkMode: "container:abc123",
			},
		},
		Config: &container.Config{Image: "alpine"},
	}
	_, err := FromInspect(in, "alpine:latest")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestRebaseOnImage(t *testing.T) {
	oldImg := &container.Config{
		Env:          []string{"PATH=/usr/bin", "BODY_SIZE_LIMIT=64M", "NODE_ENV=production"},
		Entrypoint:   []string{"/nodejs/bin/node"},
		Cmd:          []string{"build"},
		WorkingDir:   "/app",
		User:         "65532",
		StopSignal:   "SIGTERM",
		Healthcheck:  &container.HealthConfig{Test: []string{"CMD", "true"}},
		Labels:       map[string]string{"org.opencontainers.image.version": "1.0", "keep": "image"},
		ExposedPorts: nat.PortSet{"3000/tcp": {}},
		Volumes:      map[string]struct{}{"/data": {}},
	}
	// What docker inspect shows: the image config merged with the user's.
	cfg := &container.Config{
		Env:          []string{"PATH=/usr/bin", "BODY_SIZE_LIMIT=64M", "NODE_ENV=staging", "SECRET=x"},
		Entrypoint:   []string{"/nodejs/bin/node"},
		Cmd:          []string{"build"},
		ArgsEscaped:  true,
		WorkingDir:   "/app",
		User:         "1000",
		StopSignal:   "SIGTERM",
		Healthcheck:  &container.HealthConfig{Test: []string{"CMD", "true"}},
		Labels:       map[string]string{"org.opencontainers.image.version": "1.0", "keep": "user", "com.docker.compose.service": "twin"},
		ExposedPorts: nat.PortSet{"3000/tcp": {}, "9000/tcp": {}},
		Volumes:      map[string]struct{}{"/data": {}, "/extra": {}},
	}

	RebaseOnImage(cfg, oldImg)

	if want := []string{"NODE_ENV=staging", "SECRET=x"}; !slices.Equal(cfg.Env, want) {
		t.Errorf("Env %v want %v", cfg.Env, want)
	}
	if cfg.Entrypoint != nil || cfg.Cmd != nil || cfg.ArgsEscaped {
		t.Errorf("Entrypoint %v Cmd %v ArgsEscaped %v want unset", cfg.Entrypoint, cfg.Cmd, cfg.ArgsEscaped)
	}
	if cfg.WorkingDir != "" || cfg.StopSignal != "" || cfg.Healthcheck != nil {
		t.Errorf("WorkingDir %q StopSignal %q Healthcheck %v want unset", cfg.WorkingDir, cfg.StopSignal, cfg.Healthcheck)
	}
	if cfg.User != "1000" {
		t.Errorf("User %q want the user's 1000", cfg.User)
	}
	if want := map[string]string{"keep": "user", "com.docker.compose.service": "twin"}; !maps.Equal(cfg.Labels, want) {
		t.Errorf("Labels %v want %v", cfg.Labels, want)
	}
	if _, ok := cfg.ExposedPorts["3000/tcp"]; ok || len(cfg.ExposedPorts) != 1 {
		t.Errorf("ExposedPorts %v want only 9000/tcp", cfg.ExposedPorts)
	}
	if _, ok := cfg.Volumes["/data"]; ok || len(cfg.Volumes) != 1 {
		t.Errorf("Volumes %v want only /extra", cfg.Volumes)
	}
}

func TestRebaseOnImage_userEntrypointKeepsCmd(t *testing.T) {
	oldImg := &container.Config{Entrypoint: []string{"/entry"}, Cmd: []string{"serve"}}
	cfg := &container.Config{Entrypoint: []string{"/custom"}, Cmd: []string{"serve"}}

	RebaseOnImage(cfg, oldImg)

	if !slices.Equal(cfg.Entrypoint, []string{"/custom"}) || !slices.Equal(cfg.Cmd, []string{"serve"}) {
		t.Fatalf("Entrypoint %v Cmd %v want both kept", cfg.Entrypoint, cfg.Cmd)
	}
}

func TestRebaseOnImage_noOldImage(t *testing.T) {
	cfg := &container.Config{Env: []string{"A=1"}, Cmd: []string{"x"}}
	RebaseOnImage(cfg, nil)
	if !slices.Equal(cfg.Env, []string{"A=1"}) || !slices.Equal(cfg.Cmd, []string{"x"}) {
		t.Fatalf("config changed without an old image: %+v", cfg)
	}
}

func TestFromInspect_doesNotShareMaps(t *testing.T) {
	in := types.ContainerJSON{
		ContainerJSONBase: &types.ContainerJSONBase{Name: "/a", HostConfig: &container.HostConfig{}},
		Config: &container.Config{
			Env:    []string{"A=1"},
			Labels: map[string]string{"l": "v"},
		},
	}
	p, err := FromInspect(in, "img")
	if err != nil {
		t.Fatal(err)
	}
	RebaseOnImage(p.Config, &container.Config{Env: []string{"A=1"}, Labels: map[string]string{"l": "v"}})
	if len(in.Config.Env) != 1 || in.Config.Labels["l"] != "v" {
		t.Fatalf("inspect data changed: %+v", in.Config)
	}
}
