package sshclient

import (
	"context"
	"sync"
	"time"
)

const DefaultIdleTTL = 5 * time.Minute

// Pool manages long-lived SSH/SFTP connections keyed by hostID.
type Pool struct {
	mu      sync.Mutex
	conns   map[string]*Conn
	idleTTL time.Duration
	dialFn  func(ctx context.Context, hostID string, cfg DialConfig) (*Conn, error)
}

func NewPool(idleTTL time.Duration) *Pool {
	if idleTTL <= 0 {
		idleTTL = DefaultIdleTTL
	}
	return &Pool{
		conns:   map[string]*Conn{},
		idleTTL: idleTTL,
		dialFn:  Dial,
	}
}

// Peek returns the cached connection without sending any network keepalive
// probe, so UI/summary queries never block on dead TCP sockets.
func (p *Pool) Peek(hostID string) *Conn {
	p.mu.Lock()
	conn := p.conns[hostID]
	if conn != nil && (conn.Closed() || time.Since(conn.LastUsed()) > p.idleTTL) {
		delete(p.conns, hostID)
		p.mu.Unlock()
		_ = conn.Close()
		return nil
	}
	p.mu.Unlock()
	return conn
}

// Get returns a live cached connection or nil if not connected.
func (p *Pool) Get(hostID string) *Conn {
	p.mu.Lock()
	conn := p.conns[hostID]
	if conn != nil && time.Since(conn.LastUsed()) > p.idleTTL {
		delete(p.conns, hostID)
		p.mu.Unlock()
		_ = conn.Close()
		return nil
	}
	p.mu.Unlock()

	if conn == nil {
		return nil
	}
	if !conn.Alive() {
		p.Disconnect(hostID)
		return nil
	}
	conn.Touch()
	return conn
}

// Connect returns an existing healthy connection or dials a new one.
func (p *Pool) Connect(ctx context.Context, hostID string, cfg DialConfig) (*Conn, error) {
	if existing := p.Get(hostID); existing != nil {
		return existing, nil
	}
	conn, err := p.dialFn(ctx, hostID, cfg)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	if old := p.conns[hostID]; old != nil {
		_ = old.Close()
	}
	p.conns[hostID] = conn
	p.mu.Unlock()
	return conn, nil
}

// Disconnect closes and removes the connection for hostID.
func (p *Pool) Disconnect(hostID string) {
	p.mu.Lock()
	conn := p.conns[hostID]
	delete(p.conns, hostID)
	p.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// CloseAll closes every active connection in the pool.
func (p *Pool) CloseAll() {
	p.mu.Lock()
	conns := make([]*Conn, 0, len(p.conns))
	for id, c := range p.conns {
		conns = append(conns, c)
		delete(p.conns, id)
	}
	p.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}
