package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newMockHTTPClient(fn roundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

func mockStringResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func TestFindDockerSocket(t *testing.T) {
	sock := FindDockerSocket()
	t.Logf("Detected Docker socket: '%s'", sock)

	tmpFile, err := os.CreateTemp("", "docker-test-*.sock")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	origHost := os.Getenv("DOCKER_HOST")
	defer os.Setenv("DOCKER_HOST", origHost)

	origContainerHost := os.Getenv("CONTAINER_HOST")
	defer os.Setenv("CONTAINER_HOST", origContainerHost)

	origPodmanSocket := os.Getenv("PODMAN_SOCKET")
	defer os.Setenv("PODMAN_SOCKET", origPodmanSocket)

	// 1. DOCKER_HOST
	os.Setenv("DOCKER_HOST", "unix://"+tmpFile.Name())
	detected := FindDockerSocket()
	if detected != tmpFile.Name() {
		t.Errorf("expected '%s', got '%s'", tmpFile.Name(), detected)
	}
	os.Setenv("DOCKER_HOST", "")

	// 2. CONTAINER_HOST
	os.Setenv("CONTAINER_HOST", "unix:"+tmpFile.Name())
	detected = FindDockerSocket()
	if detected != tmpFile.Name() {
		t.Errorf("expected '%s', got '%s'", tmpFile.Name(), detected)
	}
	os.Setenv("CONTAINER_HOST", "")

	// 3. PODMAN_SOCKET
	os.Setenv("PODMAN_SOCKET", "unix://"+tmpFile.Name())
	detected = FindDockerSocket()
	if detected != tmpFile.Name() {
		t.Errorf("expected '%s', got '%s'", tmpFile.Name(), detected)
	}
	os.Setenv("PODMAN_SOCKET", "")

	// 4. CustomSocketPath
	SetCustomSocketPath("unix://" + tmpFile.Name())
	detected = FindDockerSocket()
	if detected != tmpFile.Name() {
		t.Errorf("expected '%s', got '%s'", tmpFile.Name(), detected)
	}
	SetCustomSocketPath("")
}

func TestGetContainerCLI_Lookups(t *testing.T) {
	origLookPath := ExecLookPath
	defer func() { ExecLookPath = origLookPath }()

	// 1. Docker found
	ExecLookPath = func(file string) (string, error) {
		if file == "docker" {
			return "/usr/bin/docker", nil
		}
		return "", os.ErrNotExist
	}
	if cli := GetContainerCLI(); cli != "docker" {
		t.Errorf("expected 'docker', got '%s'", cli)
	}

	// 2. Only Podman found
	ExecLookPath = func(file string) (string, error) {
		if file == "podman" {
			return "/usr/bin/podman", nil
		}
		return "", os.ErrNotExist
	}
	if cli := GetContainerCLI(); cli != "podman" {
		t.Errorf("expected 'podman', got '%s'", cli)
	}

	// 3. Neither found -> defaults to "docker"
	ExecLookPath = func(file string) (string, error) {
		return "", os.ErrNotExist
	}
	if cli := GetContainerCLI(); cli != "docker" {
		t.Errorf("expected 'docker', got '%s'", cli)
	}
}

func TestIsDockerCLIAvailable_Checker(t *testing.T) {
	restore := SetDockerCLIAvailableCheckerForTesting(func() bool {
		return true
	})
	if !IsDockerCLIAvailable() {
		t.Errorf("expected true from overridden checker")
	}
	restore()

	restore = SetDockerCLIAvailableCheckerForTesting(func() bool {
		return false
	})
	if IsDockerCLIAvailable() {
		t.Errorf("expected false from overridden checker")
	}
	restore()
}

func TestRegisterHookPointers(_ *testing.T) {
	var sf func() string
	var scf func(string) *http.Client
	var cr func(context.Context, ...string) ([]byte, error)
	var elp func(string) (string, error)

	RegisterHookPointers(&sf, &scf, &cr, &elp)
	// Clear hook pointers
	RegisterHookPointers(nil, nil, nil, nil)
}

func TestSocketClientPool(t *testing.T) {
	ResetSocketClientsPool()

	sockPath := "/var/run/docker.sock"
	c1 := GetSocketHTTPClient(sockPath)
	c2 := GetSocketHTTPClient(sockPath)

	if c1 != c2 {
		t.Errorf("expected pooled http.Client to return identical pointer, got %p vs %p", c1, c2)
	}

	c3 := GetSocketHTTPClient("/run/podman/podman.sock")
	if c1 == c3 {
		t.Errorf("different socket paths must return distinct clients")
	}

	ResetSocketClientsPool()
}

// newShortUnixSocketPath creates a temporary Unix socket path safely below
// Unix/BSD sockaddr_un.sun_path limits (104 bytes on FreeBSD, 108 on Linux) even when $TMPDIR is long.
func newShortUnixSocketPath(t *testing.T, name string) string {
	t.Helper()
	var dir string
	var err error
	if info, statErr := os.Stat("/tmp"); statErr == nil && info.IsDir() {
		dir, err = os.MkdirTemp("/tmp", "cctl-*")
	}
	if dir == "" || err != nil {
		dir, err = os.MkdirTemp("", "cctl-*")
	}
	if err != nil {
		t.Fatalf("failed to create temp dir for unix socket: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
	})
	sockPath := filepath.Join(dir, name)
	if len(sockPath) >= 104 {
		t.Fatalf("unix socket path %q (%d bytes) exceeds Unix/BSD sun_path limit", sockPath, len(sockPath))
	}
	return sockPath
}

func TestCanConnectToSocket(t *testing.T) {
	if CanConnectToSocket("") {
		t.Errorf("expected empty path to return false")
	}
	if CanConnectToSocket("/nonexistent/socket.sock") {
		t.Errorf("expected nonexistent socket to return false")
	}

	sockPath := newShortUnixSocketPath(t, "test.sock")
	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("failed to create unix listener: %v", err)
	}
	defer listener.Close()

	if !CanConnectToSocket(sockPath) {
		t.Errorf("expected active unix listener to return true")
	}
}

func TestSocketClassification(t *testing.T) {
	if !IsPodmanSocket("/run/podman/podman.sock") {
		t.Errorf("expected podman socket to be detected")
	}
	if IsPodmanSocket("/var/run/docker.sock") {
		t.Errorf("docker socket detected as podman")
	}

	if !IsRootlessSocket("/run/user/1000/docker.sock") {
		t.Errorf("expected rootless socket to be detected")
	}
	if IsRootlessSocket("/var/run/docker.sock") {
		t.Errorf("system socket detected as rootless")
	}
}

func TestCustomSocketPath(_ *testing.T) {
	SetCustomSocketPath("/custom/docker.sock")
	defer SetCustomSocketPath("")
}

func TestDefaultCLIRunner(_ *testing.T) {
	ctx := context.Background()
	_, _ = DefaultCLIRunner(ctx, "--version")
	_, _ = DefaultCLIRunner(nil, "--version")
}

func TestFetchDockerResourceJSON(t *testing.T) {
	origFactory := SocketClientFactory
	defer func() { SocketClientFactory = origFactory }()

	SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/test" {
				data, _ := json.Marshal(map[string]string{"key": "value"})
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(data)),
				}, nil
			}
			if req.URL.Path == "/malformed" {
				return mockStringResponse(http.StatusOK, "{invalid-json"), nil
			}
			if req.URL.Path == "/network-error" {
				return nil, net.UnknownNetworkError("fail")
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	var res map[string]string
	err := FetchDockerResourceJSON("/tmp/mock.sock", "/test", &res)
	if err != nil {
		t.Fatalf("FetchDockerResourceJSON failed: %v", err)
	}
	if res["key"] != "value" {
		t.Errorf("expected value, got %s", res["key"])
	}

	err = FetchDockerResourceJSON("/tmp/mock.sock", "/bad", &res)
	if err == nil {
		t.Errorf("expected error for 404 response")
	}

	err = FetchDockerResourceJSON("/tmp/mock.sock", "/malformed", &res)
	if err == nil {
		t.Errorf("expected error for malformed JSON")
	}

	err = FetchDockerResourceJSON("/tmp/mock.sock", "/network-error", &res)
	if err == nil {
		t.Errorf("expected error for network failure")
	}
}

func TestGetSocketHTTPClient_DialContext(t *testing.T) {
	sockPath := newShortUnixSocketPath(t, "http_test.sock")

	listener, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("failed to create unix listener: %v", err)
	}
	defer listener.Close()

	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ping":"pong"}`))
		}),
	}
	go func() {
		_ = server.Serve(listener)
	}()
	defer server.Close()

	client := GetSocketHTTPClient(sockPath)
	resp, err := client.Get("http://localhost/ping")
	if err != nil {
		t.Fatalf("failed to GET over unix socket: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK, got %d", resp.StatusCode)
	}
}

func TestReadLimited(t *testing.T) {
	data, err := ReadLimited(strings.NewReader("hello"), 5)
	if err != nil || string(data) != "hello" {
		t.Fatalf("expected exact limit read to succeed, got %q, err=%v", string(data), err)
	}

	if _, err := ReadLimited(strings.NewReader("hello!"), 5); err == nil || !strings.Contains(err.Error(), "exceeds 5 byte limit") {
		t.Errorf("expected limit exceeded error, got %v", err)
	}

	if _, err := ReadLimited(nil, 5); err == nil {
		t.Errorf("expected error for nil reader")
	}
}

func TestReadHTTPError(t *testing.T) {
	errEmpty := ReadHTTPError(mockStringResponse(http.StatusNotFound, "   \n"))
	if errEmpty == nil || !strings.Contains(errEmpty.Error(), "HTTP 404") || !strings.Contains(errEmpty.Error(), "Not Found") {
		t.Errorf("expected HTTP 404 (Not Found), got %v", errEmpty)
	}

	errBody := ReadHTTPError(mockStringResponse(http.StatusConflict, "  container still running \n"))
	if errBody == nil || errBody.Error() != "HTTP 409: container still running" {
		t.Errorf("expected trimmed HTTP 409 error, got %v", errBody)
	}

	oversized := strings.Repeat("x", int(MaxErrorBodyBytes)+100)
	errOversized := ReadHTTPError(mockStringResponse(http.StatusInternalServerError, oversized))
	if errOversized == nil || len(errOversized.Error()) > int(MaxErrorBodyBytes)+32 {
		t.Errorf("expected bounded error message, got length %d", len(errOversized.Error()))
	}
}

func TestFormatCLIError(t *testing.T) {
	baseErr := os.ErrNotExist

	err1 := FormatCLIError("start container", "web", nil, baseErr)
	if err1 == nil || !strings.Contains(err1.Error(), "start container web failed") || !strings.Contains(err1.Error(), baseErr.Error()) {
		t.Errorf("unexpected FormatCLIError with empty output: %v", err1)
	}

	err2 := FormatCLIError("remove image", "alpine", []byte("  No such image  \n"), baseErr)
	if err2 == nil || !strings.Contains(err2.Error(), "remove image alpine failed") || !strings.Contains(err2.Error(), "No such image") {
		t.Errorf("unexpected FormatCLIError with output: %v", err2)
	}

	err3 := FormatCLIError("prune system", "", []byte("   "), nil)
	if err3 == nil || err3.Error() == "" {
		t.Errorf("FormatCLIError must never return nil or empty error, got %v", err3)
	}
}

func TestFetchDockerResourceJSON_ExceedsLimit(t *testing.T) {
	origFactory := SocketClientFactory
	defer func() { SocketClientFactory = origFactory }()

	oversized := bytes.Repeat([]byte(" "), int(MaxAPIResponseBytes)+1)
	SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(oversized)),
				Header:     make(http.Header),
			}, nil
		})
	}

	var out map[string]any
	err := FetchDockerResourceJSON("/tmp/mock.sock", "/containers/json", &out)
	if err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Errorf("expected byte limit error, got %v", err)
	}
}

func TestFindDockerSocket_RejectsUnsafeOverrides(t *testing.T) {
	origFinder := DockerSocketFinder
	defer func() { DockerSocketFinder = origFinder }()

	origDockerHost := os.Getenv("DOCKER_HOST")
	origContainerHost := os.Getenv("CONTAINER_HOST")
	origPodmanSocket := os.Getenv("PODMAN_SOCKET")
	defer func() {
		_ = os.Setenv("DOCKER_HOST", origDockerHost)
		_ = os.Setenv("CONTAINER_HOST", origContainerHost)
		_ = os.Setenv("PODMAN_SOCKET", origPodmanSocket)
		SetCustomSocketPath("")
	}()
	_ = os.Unsetenv("DOCKER_HOST")
	_ = os.Unsetenv("CONTAINER_HOST")
	_ = os.Unsetenv("PODMAN_SOCKET")

	tmpDir := t.TempDir()
	relSock := filepath.Join(tmpDir, "local.sock")
	if err := os.WriteFile(relSock, nil, 0600); err != nil {
		t.Fatalf("failed to create sock placeholder: %v", err)
	}

	origWD, _ := os.Getwd()
	defer func() { _ = os.Chdir(origWD) }()
	_ = os.Chdir(tmpDir)

	for _, bad := range []string{"./local.sock", "local.sock", "tcp://127.0.0.1:2375", tmpDir} {
		SetCustomSocketPath(bad)
		if resolved := resolveLocalUnixSocket(bad); resolved != "" {
			t.Errorf("resolveLocalUnixSocket(%q) = %q, want empty", bad, resolved)
		}
	}
}

func TestCappedBuffer_TruncatesAtLimit(t *testing.T) {
	buf := &cappedBuffer{limit: 8}
	n, err := buf.Write([]byte("12345"))
	if err != nil || n != 5 {
		t.Fatalf("first write failed: n=%d err=%v", n, err)
	}
	n, err = buf.Write([]byte("67890"))
	if err != nil || n != 5 {
		t.Fatalf("second write failed: n=%d err=%v", n, err)
	}
	n, err = buf.Write([]byte("extra"))
	if err != nil || n != 5 {
		t.Fatalf("overflow write should discard cleanly: n=%d err=%v", n, err)
	}
	if got := buf.buf.String(); got != "12345678" {
		t.Errorf("expected capped buffer content %q, got %q", "12345678", got)
	}
}

func TestFetchDockerResourceJSON_IncludesHTTPErrorBody(t *testing.T) {
	origFactory := SocketClientFactory
	defer func() { SocketClientFactory = origFactory }()

	SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
			return mockStringResponse(http.StatusServiceUnavailable, "daemon shutting down"), nil
		})
	}

	var out map[string]any
	err := FetchDockerResourceJSON("/tmp/mock.sock", "/info", &out)
	if err == nil || !strings.Contains(err.Error(), "HTTP 503: daemon shutting down") {
		t.Errorf("expected HTTP 503 with daemon message, got %v", err)
	}
}
