package progress

import (
	"regexp"
	"strconv"
	"strings"
)

var progressMarkerRE = regexp.MustCompile(`^::progress\s+(.+)$`)

// ParseMarker reads a progress marker a job or guest script printed on its own line:
//
//	::progress percent=40 message="Copy WebApp publish tree"
//
// Values may be quoted to contain spaces. percent is -1 when the marker carries none.
func ParseMarker(line string) (percent int, message string, ok bool) {
	m := progressMarkerRE.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return 0, "", false
	}
	percent = -1
	for key, val := range markerFields(m[1]) {
		switch key {
		case "percent":
			if n, err := strconv.Atoi(val); err == nil {
				percent = n
			}
		case "message":
			message = val
		}
	}
	if percent < 0 && message == "" {
		return 0, "", false
	}
	return percent, message, true
}

// markerFields splits `key=value key2="quoted value"` into a map.
func markerFields(s string) map[string]string {
	fields := map[string]string{}
	for i := 0; i < len(s); {
		for i < len(s) && s[i] == ' ' {
			i++
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			break
		}
		key := s[i : i+eq]
		i += eq + 1
		var val string
		if i < len(s) && s[i] == '"' {
			end := strings.IndexByte(s[i+1:], '"')
			if end < 0 {
				val, i = s[i+1:], len(s)
			} else {
				val, i = s[i+1:i+1+end], i+end+2
			}
		} else {
			end := strings.IndexByte(s[i:], ' ')
			if end < 0 {
				val, i = s[i:], len(s)
			} else {
				val, i = s[i:i+end], i+end
			}
		}
		if key = strings.TrimSpace(key); key != "" && !strings.Contains(key, " ") {
			fields[key] = val
		}
	}
	return fields
}
