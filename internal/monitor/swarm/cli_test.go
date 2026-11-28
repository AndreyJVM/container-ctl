package swarm

import "testing"

func TestParseSwarmCLIInfo(t *testing.T) {
	activeOutput := "active true 3 1"
	active, isMgr, nodes, mgrs := parseSwarmCLIInfo(activeOutput)
	if !active || !isMgr || nodes != 3 || mgrs != 1 {
		t.Errorf("parseSwarmCLIInfo(%q) = (%v, %v, %d, %d); want (true, true, 3, 1)", activeOutput, active, isMgr, nodes, mgrs)
	}

	inactiveOutput := "inactive false 0 0"
	active, _, _, _ = parseSwarmCLIInfo(inactiveOutput)
	if active {
		t.Errorf("expected active=false for inactive output")
	}

	emptyOutput := ""
	active, _, _, _ = parseSwarmCLIInfo(emptyOutput)
	if active {
		t.Errorf("expected active=false for empty output")
	}
}

func TestParseSwarmCLINodes(t *testing.T) {
	output := `{"ID":"node1234567890","Hostname":"host-1","Status":"Ready","Availability":"Active","ManagerStatus":"Leader"}` + "\n" +
		`{"ID":"worker123456789","Hostname":"host-2","Status":"Down","Availability":"Drain","ManagerStatus":""}` + "\n\n"
	nodes, err := parseSwarmCLINodes(output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodes))
	}
	if nodes[0].ID != "node12345678" || nodes[0].Hostname != "host-1" || nodes[0].Role != "manager" || !nodes[0].IsLeader {
		t.Errorf("unexpected leader node: %+v", nodes[0])
	}
	if nodes[1].ID != "worker123456" || nodes[1].Role != "worker" || nodes[1].IsLeader {
		t.Errorf("unexpected worker node: %+v", nodes[1])
	}

	// Empty input returns nil without error
	emptyNodes, err := parseSwarmCLINodes("   \n\n")
	if err != nil || len(emptyNodes) != 0 {
		t.Errorf("expected (0, nil) for empty input, got (%d, %v)", len(emptyNodes), err)
	}

	// Malformed JSON returns error
	if _, err := parseSwarmCLINodes("not-json\n"); err == nil {
		t.Errorf("expected error for malformed node JSON")
	}
}

func TestParseSwarmCLIServices(t *testing.T) {
	output := `{"ID":"svc1234567890","Name":"api-service","Mode":"replicated","Replicas":"2/2","Image":"api:v1@sha256:abc","Ports":"*:8080->80/tcp"}` + "\n" +
		`{"ID":"svcGlobal12345","Name":"logger","Mode":"global","Replicas":"1/1 (global)","Image":"fluentd:latest","Ports":""}` + "\n"
	svcs, err := parseSwarmCLIServices(output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(svcs) != 2 {
		t.Fatalf("expected 2 services, got %d", len(svcs))
	}
	if svcs[0].Name != "api-service" || svcs[0].RunningReplicas != 2 || svcs[0].TargetReplicas != 2 || svcs[0].Image != "api:v1" {
		t.Errorf("unexpected replicated service: %+v", svcs[0])
	}
	if svcs[1].Name != "logger" || svcs[1].Mode != "global" || svcs[1].RunningReplicas != 1 || svcs[1].TargetReplicas != 1 {
		t.Errorf("unexpected global service: %+v", svcs[1])
	}

	// Empty input returns nil without error
	emptySvcs, err := parseSwarmCLIServices("   \n\n")
	if err != nil || len(emptySvcs) != 0 {
		t.Errorf("expected (0, nil) for empty input, got (%d, %v)", len(emptySvcs), err)
	}

	// Malformed JSON returns error
	if _, err := parseSwarmCLIServices(`{"ID":"broken"`); err == nil {
		t.Errorf("expected error for malformed service JSON")
	}
}
