package recreate

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
)

// Params holds inputs for replacing a container with a new image.
type Params struct {
	Config           *container.Config
	HostConfig       *container.HostConfig
	NetworkingConfig *network.NetworkingConfig
	Name             string
}

// FromInspect builds create parameters from an inspected container, pointing at imageRef.
func FromInspect(in types.ContainerJSON, imageRef string) (*Params, error) {
	if in.ContainerJSONBase == nil || in.Config == nil || in.HostConfig == nil {
		return nil, errors.New("incomplete container inspect data")
	}

	if strings.HasPrefix(string(in.HostConfig.NetworkMode), "container:") {
		return nil, fmt.Errorf("unsupported NetworkMode %q (shared network stack)", in.HostConfig.NetworkMode)
	}

	name := strings.TrimPrefix(in.Name, "/")
	cfg := *in.Config
	cfg.Image = imageRef
	// Own copies, so RebaseOnImage and label edits don't change the inspect data.
	cfg.Env = slices.Clone(cfg.Env)
	cfg.Labels = maps.Clone(cfg.Labels)
	cfg.ExposedPorts = maps.Clone(cfg.ExposedPorts)
	cfg.Volumes = maps.Clone(cfg.Volumes)

	hc := *in.HostConfig

	p := &Params{
		Config:     &cfg,
		HostConfig: &hc,
		Name:       name,
	}
	if in.NetworkSettings != nil && len(in.NetworkSettings.Networks) > 0 {
		p.NetworkingConfig = networkingFromInspect(in.NetworkSettings.Networks)
	}
	return p, nil
}

// RebaseOnImage removes from cfg the values the container inherited from
// oldImg, so that Docker fills them from the new image on create. The
// inspected container config is the image config merged with the user's
// settings; copied as is, it would pin the old image's ENV, CMD, ENTRYPOINT,
// labels and so on, and changes to them in a new image would never apply.
//
// A value is treated as inherited when it equals the old image's. A user
// setting that happens to match the old image default is therefore replaced
// by the new image's default (the same rule Watchtower uses). It does nothing
// when the old image config is missing.
func RebaseOnImage(cfg, oldImg *container.Config) {
	if cfg == nil || oldImg == nil {
		return
	}

	cfg.Env = withoutImageEnv(cfg.Env, oldImg.Env)

	if slices.Equal(cfg.Entrypoint, oldImg.Entrypoint) {
		cfg.Entrypoint = nil
		// Docker takes the image CMD only when ENTRYPOINT is unset too, so a
		// CMD is dropped only together with an inherited ENTRYPOINT.
		if slices.Equal(cfg.Cmd, oldImg.Cmd) {
			cfg.Cmd = nil
			cfg.ArgsEscaped = false
		}
	}

	if cfg.WorkingDir == oldImg.WorkingDir {
		cfg.WorkingDir = ""
	}
	if cfg.User == oldImg.User {
		cfg.User = ""
	}
	if cfg.StopSignal == oldImg.StopSignal {
		cfg.StopSignal = ""
	}
	if reflect.DeepEqual(cfg.Healthcheck, oldImg.Healthcheck) {
		cfg.Healthcheck = nil
	}
	if slices.Equal(cfg.Shell, oldImg.Shell) {
		cfg.Shell = nil
	}

	for k, v := range oldImg.Labels {
		if cur, ok := cfg.Labels[k]; ok && cur == v {
			delete(cfg.Labels, k)
		}
	}
	for p := range oldImg.ExposedPorts {
		delete(cfg.ExposedPorts, p)
	}
	for v := range oldImg.Volumes {
		delete(cfg.Volumes, v)
	}
}

// withoutImageEnv drops the KEY=VALUE entries of env that appear unchanged in
// imageEnv. Docker merges the new image's ENV back in on create, with the
// container's entries taking precedence.
func withoutImageEnv(env, imageEnv []string) []string {
	if len(env) == 0 || len(imageEnv) == 0 {
		return env
	}
	inherited := make(map[string]struct{}, len(imageEnv))
	for _, e := range imageEnv {
		inherited[e] = struct{}{}
	}
	out := make([]string, 0, len(env))
	for _, e := range env {
		if _, ok := inherited[e]; !ok {
			out = append(out, e)
		}
	}
	return out
}

func networkingFromInspect(endpoints map[string]*network.EndpointSettings) *network.NetworkingConfig {
	out := make(map[string]*network.EndpointSettings, len(endpoints))
	for n, ep := range endpoints {
		out[n] = endpointForCreate(ep)
	}
	return &network.NetworkingConfig{EndpointsConfig: out}
}

func endpointForCreate(ep *network.EndpointSettings) *network.EndpointSettings {
	if ep == nil {
		return nil
	}
	c := ep.Copy()
	// Operational data is reassigned on attach; clear to satisfy API validation.
	c.NetworkID = ""
	c.EndpointID = ""
	c.Gateway = ""
	c.IPAddress = ""
	c.IPPrefixLen = 0
	c.IPv6Gateway = ""
	c.GlobalIPv6Address = ""
	c.GlobalIPv6PrefixLen = 0
	c.MacAddress = ""
	c.DNSNames = nil
	return c
}
