package vminput

import (
	"fmt"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

const absMax = 0x7fff
const defaultKeyHoldMS = 60

var namedKeys = map[string]string{
	"enter": "ret", "return": "ret", "ret": "ret", "esc": "esc", "escape": "esc",
	"tab": "tab", "space": "spc", "spc": "spc", "backspace": "backspace",
	"delete": "delete", "del": "delete", "insert": "insert", "ins": "insert",
	"home": "home", "end": "end", "pageup": "pgup", "pgup": "pgup",
	"pagedown": "pgdn", "pgdn": "pgdn", "up": "up", "down": "down",
	"left": "left", "right": "right", "ctrl": "ctrl", "control": "ctrl",
	"alt": "alt", "shift": "shift", "win": "meta_l", "meta": "meta_l",
	"super": "meta_l", "cmd": "meta_l", "menu": "menu", "print": "print",
	"capslock": "caps_lock", "minus": "minus", "plus": "kp_add",
}

func init() {
	for n := 1; n <= 12; n++ {
		namedKeys[fmt.Sprintf("f%d", n)] = fmt.Sprintf("f%d", n)
	}
}

type charKey struct {
	qcode string
	shift bool
}

var charKeys = map[rune]charKey{}

func init() {
	charKeys[' '] = charKey{"spc", false}
	charKeys['\n'] = charKey{"ret", false}
	charKeys['\t'] = charKey{"tab", false}
	charKeys['-'] = charKey{"minus", false}
	charKeys['_'] = charKey{"minus", true}
	charKeys['='] = charKey{"equal", false}
	charKeys['+'] = charKey{"equal", true}
	charKeys['['] = charKey{"bracket_left", false}
	charKeys['{'] = charKey{"bracket_left", true}
	charKeys[']'] = charKey{"bracket_right", false}
	charKeys['}'] = charKey{"bracket_right", true}
	charKeys['\\'] = charKey{"backslash", false}
	charKeys['|'] = charKey{"backslash", true}
	charKeys[';'] = charKey{"semicolon", false}
	charKeys[':'] = charKey{"semicolon", true}
	charKeys['\''] = charKey{"apostrophe", false}
	charKeys['"'] = charKey{"apostrophe", true}
	charKeys['`'] = charKey{"grave_accent", false}
	charKeys['~'] = charKey{"grave_accent", true}
	charKeys[','] = charKey{"comma", false}
	charKeys['<'] = charKey{"comma", true}
	charKeys['.'] = charKey{"dot", false}
	charKeys['>'] = charKey{"dot", true}
	charKeys['/'] = charKey{"slash", false}
	charKeys['?'] = charKey{"slash", true}
	digits := "1234567890"
	shifted := "!@#$%^&*()"
	for i, d := range digits {
		charKeys[d] = charKey{string(d), false}
		charKeys[rune(shifted[i])] = charKey{string(d), true}
	}
	for c := 'a'; c <= 'z'; c++ {
		charKeys[c] = charKey{string(c), false}
		charKeys[c-'a'+'A'] = charKey{string(c), true}
	}
}

// Result is an input delivery outcome.
type Result struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ParseKeyCombo parses ctrl-alt-delete / win+r / enter into QMP qcodes.
func ParseKeyCombo(combo string) ([]string, error) {
	repl := strings.ReplaceAll(combo, "+", "-")
	parts := strings.Split(repl, "-")
	var qcodes []string
	for _, part := range parts {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		if q, ok := namedKeys[name]; ok {
			qcodes = append(qcodes, q)
			continue
		}
		if len(name) == 1 {
			if ck, ok := charKeys[rune(name[0])]; ok && !ck.shift {
				qcodes = append(qcodes, ck.qcode)
				continue
			}
		}
		return nil, fmt.Errorf("unknown key %q in combo %q", part, combo)
	}
	if len(qcodes) == 0 {
		return nil, fmt.Errorf("empty key combo: %q", combo)
	}
	return qcodes, nil
}

// TextToKeyChords maps US-layout ASCII to per-character qcode chords.
func TextToKeyChords(text string) ([][]string, error) {
	var chords [][]string
	for _, ch := range text {
		if ch == '\r' {
			continue
		}
		ck, ok := charKeys[ch]
		if !ok {
			return nil, fmt.Errorf("cannot type %q (only US-layout ASCII is supported)", string(ch))
		}
		if ck.shift {
			chords = append(chords, []string{"shift", ck.qcode})
		} else {
			chords = append(chords, []string{ck.qcode})
		}
	}
	return chords, nil
}

func PixelToAbs(value, extent int) (int, error) {
	if extent <= 0 {
		return 0, fmt.Errorf("invalid screen extent %d", extent)
	}
	clamped := value
	if clamped < 0 {
		clamped = 0
	}
	if clamped > extent-1 {
		clamped = extent - 1
	}
	v := int((float64(clamped) + 0.5) * float64(absMax+1) / float64(extent))
	if v > absMax {
		v = absMax
	}
	return v, nil
}

func keyValues(qcodes []string) []map[string]any {
	out := make([]map[string]any, 0, len(qcodes))
	for _, q := range qcodes {
		out = append(out, map[string]any{"type": "qcode", "data": q})
	}
	return out
}

func send(socketPath, command string, arguments map[string]any) Result {
	res := qmp.Execute(socketPath, command, arguments, 10*time.Second)
	if !res.OK {
		return Result{OK: false, Detail: res.Error}
	}
	return Result{OK: true}
}

// SendKeyCombo presses a combination such as ctrl-alt-delete.
func SendKeyCombo(socketPath, combo string, holdMS int) Result {
	if holdMS <= 0 {
		holdMS = defaultKeyHoldMS
	}
	codes, err := ParseKeyCombo(combo)
	if err != nil {
		return Result{OK: false, Detail: err.Error()}
	}
	return send(socketPath, "send-key", map[string]any{
		"keys": keyValues(codes), "hold-time": holdMS,
	})
}

// TypeText types text one character at a time.
func TypeText(socketPath, text string, delay time.Duration) Result {
	if delay <= 0 {
		delay = 70 * time.Millisecond
	}
	chords, err := TextToKeyChords(text)
	if err != nil {
		return Result{OK: false, Detail: err.Error()}
	}
	for _, chord := range chords {
		res := send(socketPath, "send-key", map[string]any{
			"keys": keyValues(chord), "hold-time": defaultKeyHoldMS,
		})
		if !res.OK {
			return res
		}
		time.Sleep(delay + time.Duration(defaultKeyHoldMS)*time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	return Result{OK: true}
}

func absEvents(x, y, width, height int) ([]map[string]any, error) {
	ax, err := PixelToAbs(x, width)
	if err != nil {
		return nil, err
	}
	ay, err := PixelToAbs(y, height)
	if err != nil {
		return nil, err
	}
	return []map[string]any{
		{"type": "abs", "data": map[string]any{"axis": "x", "value": ax}},
		{"type": "abs", "data": map[string]any{"axis": "y", "value": ay}},
	}, nil
}

// MovePointer moves the absolute pointer to pixel (x,y).
func MovePointer(socketPath string, x, y, width, height int) Result {
	events, err := absEvents(x, y, width, height)
	if err != nil {
		return Result{OK: false, Detail: err.Error()}
	}
	return send(socketPath, "input-send-event", map[string]any{"events": events})
}

// Click moves to (x,y) and clicks.
func Click(socketPath string, x, y, width, height int, button string, double bool) Result {
	btn := strings.ToLower(strings.TrimSpace(button))
	if btn == "" {
		btn = "left"
	}
	if btn != "left" && btn != "right" && btn != "middle" {
		return Result{OK: false, Detail: fmt.Sprintf("unknown mouse button %q", button)}
	}
	if res := MovePointer(socketPath, x, y, width, height); !res.OK {
		return res
	}
	n := 1
	if double {
		n = 2
	}
	for i := 0; i < n; i++ {
		for _, down := range []bool{true, false} {
			time.Sleep(50 * time.Millisecond)
			event := map[string]any{"type": "btn", "data": map[string]any{"down": down, "button": btn}}
			if res := send(socketPath, "input-send-event", map[string]any{"events": []any{event}}); !res.OK {
				return res
			}
		}
	}
	return Result{OK: true}
}
