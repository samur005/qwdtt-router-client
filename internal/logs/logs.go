package logs

import (
	"bufio"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/samur005/qwdtt-router-client/internal/profiles"
)

type Level string

const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
	LevelAudit Level = "audit"
)

type Entry struct {
	Time    time.Time `json:"time"`
	Level   Level     `json:"level"`
	Message string    `json:"message"`
	Source  string    `json:"source,omitempty"`
	IP      string    `json:"ip,omitempty"`
	Action  string    `json:"action,omitempty"`
}

type Logger struct {
	mu      sync.Mutex
	ring    []Entry
	max     int
	appFile *os.File
	audFile *os.File
}

func New(dir string, max int) (*Logger, error) {
	if max <= 0 {
		max = 2000
	}
	l := &Logger{max: max}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
		app, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			return nil, err
		}
		aud, err := os.OpenFile(filepath.Join(dir, "audit.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			_ = app.Close()
			return nil, err
		}
		l.appFile, l.audFile = app, aud
	}
	return l, nil
}

func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.appFile != nil {
		_ = l.appFile.Close()
	}
	if l.audFile != nil {
		_ = l.audFile.Close()
	}
}

func (l *Logger) Log(level Level, msg string) {
	l.add(Entry{Time: time.Now().UTC(), Level: level, Message: profiles.MaskText(msg), Source: "app"})
}

func (l *Logger) Audit(action, ip, msg string) {
	l.add(Entry{
		Time:    time.Now().UTC(),
		Level:   LevelAudit,
		Message: profiles.MaskText(msg),
		Source:  "audit",
		IP:      ip,
		Action:  action,
	})
}

func (l *Logger) add(e Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ring = append(l.ring, e)
	if len(l.ring) > l.max {
		l.ring = l.ring[len(l.ring)-l.max:]
	}
	line := e.Time.Format(time.RFC3339) + " " + string(e.Level) + " " + e.Action + " " + e.Message + "\n"
	if e.Level == LevelAudit && l.audFile != nil {
		_, _ = l.audFile.WriteString(line)
		_ = l.audFile.Sync()
	} else if l.appFile != nil {
		_, _ = l.appFile.WriteString(line)
	}
}

func (l *Logger) Recent(limit int, source string) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Entry
	for i := len(l.ring) - 1; i >= 0; i-- {
		e := l.ring[i]
		if source != "" && e.Source != source && string(e.Level) != source {
			continue
		}
		out = append(out, e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func (l *Logger) ReadFile(name string, limit int) (string, error) {
	l.mu.Lock()
	dir := ""
	if l.appFile != nil {
		dir = filepath.Dir(l.appFile.Name())
	}
	l.mu.Unlock()
	if dir == "" {
		return "", nil
	}
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, profiles.MaskText(sc.Text()))
	}
	if limit > 0 && len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	out := ""
	for _, ln := range lines {
		out += ln + "\n"
	}
	return out, sc.Err()
}
