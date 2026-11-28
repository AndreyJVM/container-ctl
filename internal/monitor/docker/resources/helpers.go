package resources

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// TruncateResourceID truncates a Docker resource ID to 12 chars.
func TruncateResourceID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// ParseBool parses a string boolean safely.
func ParseBool(value string) bool {
	parsed, _ := strconv.ParseBool(strings.TrimSpace(value))
	return parsed
}

// NonEmptyLines filters out empty lines from a string.
func NonEmptyLines(value string) []string {
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(value), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// LabelValue parses comma-separated key=value labels and returns the value for key.
func LabelValue(labels, key string) string {
	for _, label := range strings.Split(labels, ",") {
		name, value, found := strings.Cut(strings.TrimSpace(label), "=")
		if found && name == key {
			return value
		}
	}
	return ""
}

func decodeJSONLines[T any](data []byte) ([]T, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []T
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	lines := NonEmptyLines(trimmed)
	items := make([]T, 0, len(lines))
	for i, line := range lines {
		if !strings.HasPrefix(line, "{") {
			return nil, fmt.Errorf("line %d: expected JSON object", i+1)
		}
		var item T
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		items = append(items, item)
	}
	return items, nil
}

type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == `""` {
		*b = false
		return nil
	}
	var boolVal bool
	if err := json.Unmarshal(data, &boolVal); err == nil {
		*b = flexBool(boolVal)
		return nil
	}
	var strVal string
	if err := json.Unmarshal(data, &strVal); err != nil {
		return err
	}
	*b = flexBool(ParseBool(strVal))
	return nil
}

type flexLabels struct {
	raw string
	m   map[string]string
}

func (l *flexLabels) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == `""` {
		l.raw = ""
		l.m = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "{") {
		l.raw = ""
		return json.Unmarshal(data, &l.m)
	}
	l.m = nil
	return json.Unmarshal(data, &l.raw)
}

func (l flexLabels) Get(key string) string {
	if l.m != nil {
		return l.m[key]
	}
	return LabelValue(l.raw, key)
}

type flexSize int64

func (s *flexSize) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == `""` {
		*s = -1
		return nil
	}
	var num int64
	if err := json.Unmarshal(data, &num); err == nil {
		*s = flexSize(num)
		return nil
	}
	var str string
	if err := json.Unmarshal(data, &str); err != nil {
		return err
	}
	*s = flexSize(parseSizeToBytes(str))
	return nil
}
