package compose

import (
	"context"
	"errors"
	"fmt"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"strings"
	"testing"
)

func TestAuditFailedLogs(t *testing.T) {
	oldF, oldC := engine.DockerSocketFinder, engine.DockerCLIRunner
	defer func() { engine.DockerSocketFinder, engine.DockerCLIRunner = oldF, oldC }()
	engine.DockerSocketFinder = func() string { return "" }
	fail := func(context.Context, ...string) ([]byte, error) { return nil, errors.New("offline") }
	engine.DockerCLIRunner = fail
	defer SetComposeCommandRunnerForTesting(fail)()
	logs, err := GetComposeProjectLogs("app", []docker.ContainerItem{{Name: "web", ID: "id", ComposeProject: "app"}}, 50)
	if err == nil {
		t.Errorf("all reads failed, received success: %s", logs)
	}
}

func TestNoReplayAfterPartialFailure(t *testing.T) {
	failure := errors.New("partial restart")
	defer SetComposeCommandRunnerForTesting(func(context.Context, ...string) ([]byte, error) { return nil, failure })()
	err := executeComposeProjectAction("app", ActionRestart, []docker.ContainerItem{{ComposeProject: "app", ID: "one"}}, func(string) error {
		t.Error("replayed a failed restart")
		return nil
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

func TestPartialLogFailure(t *testing.T) {
	oldF, oldC := engine.DockerSocketFinder, engine.DockerCLIRunner
	defer func() { engine.DockerSocketFinder, engine.DockerCLIRunner = oldF, oldC }()
	engine.DockerSocketFinder = func() string { return "" }
	defer SetComposeCommandRunnerForTesting(func(context.Context, ...string) ([]byte, error) { return nil, errors.New("offline") })()
	engine.DockerCLIRunner = func(_ context.Context, args ...string) ([]byte, error) {
		if args[len(args)-1] == "web" {
			return []byte("ready"), nil
		}
		return nil, errors.New("offline")
	}
	logs, err := GetComposeProjectLogs("app", []docker.ContainerItem{{ID: "web", Name: "web", ComposeProject: "app"}, {ID: "db", ComposeProject: "app"}}, 20)
	if err != nil || !strings.Contains(logs, "web | ready") || !strings.Contains(logs, "1 source") {
		t.Fatal(logs, err)
	}
}

func BenchmarkComposeLogs(b *testing.B) {
	oldF, oldC := engine.DockerSocketFinder, engine.DockerCLIRunner
	defer func() { engine.DockerSocketFinder, engine.DockerCLIRunner = oldF, oldC }()
	engine.DockerSocketFinder = func() string { return "" }
	defer SetComposeCommandRunnerForTesting(func(context.Context, ...string) ([]byte, error) { return nil, errors.New("offline") })()
	engine.DockerCLIRunner = func(context.Context, ...string) ([]byte, error) { return []byte("message"), nil }
	for _, n := range []int{1, 10, 100} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			items := make([]docker.ContainerItem, n)
			for i := range items {
				items[i] = docker.ContainerItem{ComposeProject: "app", ID: "web", Name: "web"}
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := GetComposeProjectLogs("app", items, 100); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
