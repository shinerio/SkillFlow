package main

import (
	"fmt"
	"sync"

	promptcatalogapp "github.com/shinerio/skillflow/core/promptcatalog/app"
)

type PromptImportPrepareResult struct {
	SessionID string                          `json:"sessionId"`
	Creates   []promptcatalogapp.ImportPrompt `json:"creates"`
	Conflicts []promptcatalogapp.ImportPrompt `json:"conflicts"`
}

type promptImportSession struct {
	FilePath string
	// Content is set by the web upload flow. Desktop sessions keep FilePath
	// and leave this nil, so the existing path-based behavior is untouched.
	Content []byte
	Preview *promptcatalogapp.ImportPreview
}

type promptImportSessionStore struct {
	mu       sync.Mutex
	nextID   uint64
	sessions map[string]*promptImportSession
}

func newPromptImportSessionStore() *promptImportSessionStore {
	return &promptImportSessionStore{
		sessions: make(map[string]*promptImportSession),
	}
}

func (s *promptImportSessionStore) Create(filePath string, preview *promptcatalogapp.ImportPreview) string {
	return s.create(filePath, nil, preview)
}

// CreateFromContent registers an uploaded prompt bundle without writing it to
// a server-side file. It is only used by the web bridge.
func (s *promptImportSessionStore) CreateFromContent(content []byte, preview *promptcatalogapp.ImportPreview) string {
	return s.create("", append([]byte(nil), content...), preview)
}

func (s *promptImportSessionStore) create(filePath string, content []byte, preview *promptcatalogapp.ImportPreview) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nextID++
	id := fmt.Sprintf("prompt-import-%d", s.nextID)
	s.sessions[id] = &promptImportSession{
		FilePath: filePath,
		Content:  content,
		Preview:  clonePromptImportPreview(preview),
	}
	return id
}

func (s *promptImportSessionStore) Get(id string) (*promptImportSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	return clonePromptImportSession(session), true
}

func (s *promptImportSessionStore) Take(id string) (*promptImportSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	delete(s.sessions, id)
	return clonePromptImportSession(session), true
}

func (s *promptImportSessionStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

func clonePromptImportSession(session *promptImportSession) *promptImportSession {
	if session == nil {
		return nil
	}
	return &promptImportSession{
		FilePath: session.FilePath,
		Content:  append([]byte(nil), session.Content...),
		Preview:  clonePromptImportPreview(session.Preview),
	}
}

func clonePromptImportPreview(preview *promptcatalogapp.ImportPreview) *promptcatalogapp.ImportPreview {
	if preview == nil {
		return nil
	}
	return &promptcatalogapp.ImportPreview{
		Creates:   append([]promptcatalogapp.ImportPrompt(nil), preview.Creates...),
		Conflicts: append([]promptcatalogapp.ImportPrompt(nil), preview.Conflicts...),
	}
}
