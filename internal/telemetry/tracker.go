package telemetry

import (
	"sync"
	"sync/atomic"
	"time"
)

type Connection struct {
	ID        uint64 `json:"id"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	Host      string `json:"host"`
	Rule      string `json:"rule"`
	Action    string `json:"action"`
	StartedAt string `json:"startedAt"`
	Upload    uint64 `json:"upload"`
	Download  uint64 `json:"download"`
}

type liveConnection struct {
	connection Connection
	upload     atomic.Uint64
	download   atomic.Uint64
}

type Tracker struct {
	mu            sync.RWMutex
	nextID        atomic.Uint64
	connections   map[uint64]*liveConnection
	totalUpload   atomic.Uint64
	totalDownload atomic.Uint64
}

func New() *Tracker {
	return &Tracker{connections: make(map[uint64]*liveConnection)}
}

func (t *Tracker) Start(source, target, host, rule, action string) uint64 {
	id := t.nextID.Add(1)
	live := &liveConnection{connection: Connection{
		ID: id, Source: source, Target: target, Host: host, Rule: rule, Action: action,
		StartedAt: time.Now().Format("15:04:05"),
	}}
	t.mu.Lock()
	t.connections[id] = live
	t.mu.Unlock()
	return id
}

func (t *Tracker) AddUpload(id uint64, n int) {
	if n <= 0 {
		return
	}
	t.totalUpload.Add(uint64(n))
	t.mu.RLock()
	live := t.connections[id]
	t.mu.RUnlock()
	if live != nil {
		live.upload.Add(uint64(n))
	}
}

func (t *Tracker) AddDownload(id uint64, n int) {
	if n <= 0 {
		return
	}
	t.totalDownload.Add(uint64(n))
	t.mu.RLock()
	live := t.connections[id]
	t.mu.RUnlock()
	if live != nil {
		live.download.Add(uint64(n))
	}
}

func (t *Tracker) Finish(id uint64) {
	t.mu.Lock()
	delete(t.connections, id)
	t.mu.Unlock()
}

func (t *Tracker) Connections() []Connection {
	t.mu.RLock()
	defer t.mu.RUnlock()
	result := make([]Connection, 0, len(t.connections))
	for _, live := range t.connections {
		item := live.connection
		item.Upload = live.upload.Load()
		item.Download = live.download.Load()
		result = append(result, item)
	}
	return result
}

func (t *Tracker) Totals() (uint64, uint64) {
	return t.totalUpload.Load(), t.totalDownload.Load()
}
