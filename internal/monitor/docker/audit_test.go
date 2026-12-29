package docker

import (
	"strings"
	"testing"
)

func TestAuditEmptyFinalPorts(t *testing.T) {
	// The first six columns are required. The sixth may be empty.
	items := parseCLIPsOutput("id\tname\timage\trunning\tUp\t\n")
	if len(items) != 1 {
		t.Errorf("last container lost when trailing fields are empty: got %d", len(items))
	}
}

func BenchmarkCLIParse100(b *testing.B) {
	data := strings.Repeat("abc\tweb\timg\trunning\tUp\t80/tcp\t\t\tbridge\ttoday\t1h\n", 100)
	b.ReportAllocs()
	for b.Loop() {
		_ = parseCLIPsOutput(data)
	}
}
