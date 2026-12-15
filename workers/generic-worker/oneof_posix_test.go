//go:build !windows

package main

import (
	"encoding/json"
	"testing"
)

func TestGeneratedOneOfPayloadAndDockerImage(t *testing.T) {
	// DockerWorkerPayload with command + image + maxRunTime overlaps
	// GenericWorkerPayload's required keys; additionalProperties:false picks
	// DockerWorkerPayload unambiguously.
	dwRaw := `{"image": "ubuntu:latest", "command": ["echo", "hi"], "maxRunTime": 60}`
	p, err := UnmarshalPayload([]byte(dwRaw))
	if err != nil {
		t.Fatalf("UnmarshalPayload(docker) failed: %v", err)
	}
	dwp, ok := p.(*DockerWorkerPayload)
	if !ok {
		t.Fatalf("expected *DockerWorkerPayload, got %T", p)
	}
	if name, ok := dwp.Image.(DockerImageName); !ok || string(name) != "ubuntu:latest" {
		t.Fatalf("expected DockerImageName(ubuntu:latest), got %#v", dwp.Image)
	}

	gwRaw := `{"command": [["echo", "hi"]], "maxRunTime": 60}`
	p2, err := UnmarshalPayload([]byte(gwRaw))
	if err != nil {
		t.Fatalf("UnmarshalPayload(generic) failed: %v", err)
	}
	if _, ok := p2.(*GenericWorkerPayload); !ok {
		t.Fatalf("expected *GenericWorkerPayload, got %T", p2)
	}

	cases := []struct {
		raw  string
		want func(DockerImage) bool
	}{
		{
			raw:  `"alpine:3.20"`,
			want: func(v DockerImage) bool { s, ok := v.(DockerImageName); return ok && s == "alpine:3.20" },
		},
		{
			raw:  `{"type": "docker-image", "name": "ubuntu:latest"}`,
			want: func(v DockerImage) bool { n, ok := v.(*NamedDockerImage); return ok && n.Name == "ubuntu:latest" },
		},
		{
			raw:  `{"type": "indexed-image", "namespace": "ns.img", "path": "public/image.tar.zst"}`,
			want: func(v DockerImage) bool { i, ok := v.(*IndexedDockerImage); return ok && i.Namespace == "ns.img" },
		},
		{
			raw: `{"type": "task-image", "taskId": "AAAAAAAAAAAAAAAAAAAAAA", "path": "public/image.tar.zst"}`,
			want: func(v DockerImage) bool {
				a, ok := v.(*DockerImageArtifact)
				return ok && a.Path == "public/image.tar.zst"
			},
		},
	}

	for _, tc := range cases {
		var d DockerWorkerPayload
		if err := json.Unmarshal([]byte(`{"image":`+tc.raw+`,"maxRunTime":60}`), &d); err != nil {
			t.Fatalf("unmarshal %s failed: %v", tc.raw, err)
		}
		if !tc.want(d.Image) {
			t.Fatalf("unexpected decoded image for %s: %#v", tc.raw, d.Image)
		}
	}
}
