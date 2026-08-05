package logbuf

import (
	"fmt"
	"sync"
	"time"
)

type Entry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type Buffer struct {
	mu      sync.RWMutex
	entries []Entry
	limit   int
}

func New(limit int) *Buffer {
	return &Buffer{limit: limit}
}

func (b *Buffer) Add(level, format string, args ...interface{}) {
	entry := Entry{
		Time:    time.Now().Format("15:04:05"),
		Level:   level,
		Message: fmt.Sprintf(format, args...),
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = append(b.entries, entry)
	if len(b.entries) > b.limit {
		b.entries = append([]Entry(nil), b.entries[len(b.entries)-b.limit:]...)
	}
}

func (b *Buffer) Info(format string, args ...interface{})  { b.Add("info", format, args...) }
func (b *Buffer) Warn(format string, args ...interface{})  { b.Add("warning", format, args...) }
func (b *Buffer) Error(format string, args ...interface{}) { b.Add("error", format, args...) }

func (b *Buffer) List() []Entry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return append([]Entry(nil), b.entries...)
}

func (b *Buffer) Clear() {
	b.mu.Lock()
	b.entries = nil
	b.mu.Unlock()
}
