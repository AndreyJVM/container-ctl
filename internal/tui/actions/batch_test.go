package actions

import (
	"errors"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
)

func TestBatchActions(t *testing.T) {
	// Backup original funcs and restore at end
	origStart := startContainerFunc
	origStop := stopContainerFunc
	origRestart := restartContainerFunc
	origKill := killContainerFunc
	origRemove := removeContainerFunc
	origRemoveImg := removeImageFunc
	origRemoveNet := removeNetworkFunc
	origRemoveVol := removeVolumeFunc
	defer func() {
		startContainerFunc = origStart
		stopContainerFunc = origStop
		restartContainerFunc = origRestart
		killContainerFunc = origKill
		removeContainerFunc = origRemove
		removeImageFunc = origRemoveImg
		removeNetworkFunc = origRemoveNet
		removeVolumeFunc = origRemoveVol
	}()

	c1 := monitor.ContainerItem{ID: "c1", Name: "app1", State: "stopped"}
	c2 := monitor.ContainerItem{ID: "c2", Name: "app2", State: "running"}
	c3 := monitor.ContainerItem{ID: "c3", Name: "app3", State: "running"}

	t.Run("empty containers return No containers selected", func(t *testing.T) {
		msg := BatchStartContainers(nil)().(FinishedMsg)
		if msg.Message != "No containers selected" {
			t.Errorf("expected No containers selected, got %q", msg.Message)
		}
	})

	t.Run("BatchStartContainers successfully starts stopped containers", func(t *testing.T) {
		startedIDs := []string{}
		startContainerFunc = func(id string) error {
			startedIDs = append(startedIDs, id)
			return nil
		}

		msg := BatchStartContainers([]monitor.ContainerItem{c1, c2})().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(startedIDs) != 1 || startedIDs[0] != "c1" {
			t.Errorf("expected c1 started, got %v", startedIDs)
		}
		if !strings.Contains(msg.Message, "Started 1 container(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchStartContainers handles errors", func(t *testing.T) {
		startContainerFunc = func(id string) error {
			return errors.New("cannot start")
		}

		msg := BatchStartContainers([]monitor.ContainerItem{c1})().(FinishedMsg)
		if msg.Err == nil {
			t.Errorf("expected error, got nil")
		}
		if !strings.Contains(msg.Message, "0 container(s), 1 failed") {
			t.Errorf("unexpected message: %s", msg.Message)
		}
	})

	t.Run("BatchStopContainers successfully stops running containers", func(t *testing.T) {
		stoppedIDs := []string{}
		stopContainerFunc = func(id string) error {
			stoppedIDs = append(stoppedIDs, id)
			return nil
		}

		msg := BatchStopContainers([]monitor.ContainerItem{c1, c2, c3})().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(stoppedIDs) != 2 {
			t.Errorf("expected 2 stopped, got %v", stoppedIDs)
		}
		if !strings.Contains(msg.Message, "Stopped 2 container(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchRestartContainers restarts all", func(t *testing.T) {
		restartedIDs := []string{}
		restartContainerFunc = func(id string) error {
			restartedIDs = append(restartedIDs, id)
			return nil
		}

		msg := BatchRestartContainers([]monitor.ContainerItem{c1, c2})().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(restartedIDs) != 2 {
			t.Errorf("expected 2 restarted, got %v", restartedIDs)
		}
		if !strings.Contains(msg.Message, "Restarted 2 container(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchKillContainers kills only running", func(t *testing.T) {
		killedIDs := []string{}
		killContainerFunc = func(id string) error {
			killedIDs = append(killedIDs, id)
			return nil
		}

		msg := BatchKillContainers([]monitor.ContainerItem{c1, c2})().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(killedIDs) != 1 || killedIDs[0] != "c2" {
			t.Errorf("expected c2 killed, got %v", killedIDs)
		}
		if !strings.Contains(msg.Message, "Force-killed 1 container(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchRemoveContainers removes all", func(t *testing.T) {
		removedIDs := []string{}
		removeContainerFunc = func(id string) error {
			removedIDs = append(removedIDs, id)
			return nil
		}

		msg := BatchRemoveContainers([]monitor.ContainerItem{c1, c2})().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(removedIDs) != 2 {
			t.Errorf("expected 2 removed, got %v", removedIDs)
		}
		if !strings.Contains(msg.Message, "Removed 2 container(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchRemoveImages removes images", func(t *testing.T) {
		removedIDs := []string{}
		removeImageFunc = func(id string, force bool) error {
			removedIDs = append(removedIDs, id)
			return nil
		}

		imgs := []monitor.DockerImage{
			{ID: "img1", Repository: "alpine"},
			{ID: "img2", Repository: "busybox"},
		}
		msg := BatchRemoveImages(imgs, false)().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(removedIDs) != 2 {
			t.Errorf("expected 2 removed, got %v", removedIDs)
		}
		if !strings.Contains(msg.Message, "Removed 2 image(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchRemoveNetworks removes networks", func(t *testing.T) {
		removedIDs := []string{}
		removeNetworkFunc = func(id string) error {
			removedIDs = append(removedIDs, id)
			return nil
		}

		nets := []monitor.DockerNetwork{
			{ID: "net1", Name: "custom-net"},
		}
		msg := BatchRemoveNetworks(nets)().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(removedIDs) != 1 || removedIDs[0] != "net1" {
			t.Errorf("expected net1 removed, got %v", removedIDs)
		}
		if !strings.Contains(msg.Message, "Removed 1 network(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("BatchRemoveVolumes removes volumes", func(t *testing.T) {
		removedNames := []string{}
		removeVolumeFunc = func(name string, force bool) error {
			removedNames = append(removedNames, name)
			return nil
		}

		vols := []monitor.DockerVolume{
			{Name: "data-vol"},
		}
		msg := BatchRemoveVolumes(vols, false)().(FinishedMsg)
		if msg.Err != nil {
			t.Errorf("unexpected error: %v", msg.Err)
		}
		if len(removedNames) != 1 || removedNames[0] != "data-vol" {
			t.Errorf("expected data-vol removed, got %v", removedNames)
		}
		if !strings.Contains(msg.Message, "Removed 1 volume(s) successfully") {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("empty inputs across all batch functions", func(t *testing.T) {
		if msg := BatchStopContainers(nil)().(FinishedMsg); msg.Message != "No containers selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
		if msg := BatchRestartContainers(nil)().(FinishedMsg); msg.Message != "No containers selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
		if msg := BatchKillContainers(nil)().(FinishedMsg); msg.Message != "No containers selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
		if msg := BatchRemoveContainers(nil)().(FinishedMsg); msg.Message != "No containers selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
		if msg := BatchRemoveImages(nil, false)().(FinishedMsg); msg.Message != "No images selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
		if msg := BatchRemoveNetworks(nil)().(FinishedMsg); msg.Message != "No networks selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
		if msg := BatchRemoveVolumes(nil, false)().(FinishedMsg); msg.Message != "No volumes selected" {
			t.Errorf("unexpected msg: %s", msg.Message)
		}
	})

	t.Run("error handling across all batch functions", func(t *testing.T) {
		stopContainerFunc = func(_ string) error { return errors.New("stop failed") }
		restartContainerFunc = func(_ string) error { return errors.New("restart failed") }
		killContainerFunc = func(_ string) error { return errors.New("kill failed") }
		removeContainerFunc = func(_ string) error { return errors.New("remove failed") }
		removeImageFunc = func(_ string, _ bool) error { return errors.New("remove image failed") }
		removeNetworkFunc = func(_ string) error { return errors.New("remove net failed") }
		removeVolumeFunc = func(_ string, _ bool) error { return errors.New("remove vol failed") }

		cRunning := []monitor.ContainerItem{{ID: "c1", Name: "app1", State: "running"}}

		msgStop := BatchStopContainers(cRunning)().(FinishedMsg)
		if msgStop.Err == nil || !strings.Contains(msgStop.Message, "0 container(s), 1 failed") {
			t.Errorf("expected batch stop failure, got %+v", msgStop)
		}

		msgRestart := BatchRestartContainers(cRunning)().(FinishedMsg)
		if msgRestart.Err == nil || !strings.Contains(msgRestart.Message, "0 container(s), 1 failed") {
			t.Errorf("expected batch restart failure, got %+v", msgRestart)
		}

		msgKill := BatchKillContainers(cRunning)().(FinishedMsg)
		if msgKill.Err == nil || !strings.Contains(msgKill.Message, "0 container(s), 1 failed") {
			t.Errorf("expected batch kill failure, got %+v", msgKill)
		}

		msgRemove := BatchRemoveContainers(cRunning)().(FinishedMsg)
		if msgRemove.Err == nil || !strings.Contains(msgRemove.Message, "0 container(s), 1 failed") {
			t.Errorf("expected batch remove failure, got %+v", msgRemove)
		}

		msgImg := BatchRemoveImages([]monitor.DockerImage{{ID: "img1"}}, false)().(FinishedMsg)
		if msgImg.Err == nil || !strings.Contains(msgImg.Message, "0 image(s), 1 failed") {
			t.Errorf("expected batch remove image failure, got %+v", msgImg)
		}

		msgNet := BatchRemoveNetworks([]monitor.DockerNetwork{{ID: "n1", Name: "net1"}})().(FinishedMsg)
		if msgNet.Err == nil || !strings.Contains(msgNet.Message, "0 network(s), 1 failed") {
			t.Errorf("expected batch remove network failure, got %+v", msgNet)
		}

		msgVol := BatchRemoveVolumes([]monitor.DockerVolume{{Name: "v1"}}, false)().(FinishedMsg)
		if msgVol.Err == nil || !strings.Contains(msgVol.Message, "0 volume(s), 1 failed") {
			t.Errorf("expected batch remove volume failure, got %+v", msgVol)
		}
	})
}
