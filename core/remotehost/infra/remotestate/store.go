package remotestate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/shinerio/skillflow/core/platform/hostfs"
	"github.com/shinerio/skillflow/core/remotehost/domain"
)

const (
	RemoteStateDirName  = ".skillflow"
	RemoteStateFileName = "managed_state.json"
)

// StateFilePath returns the canonical path of managed_state.json on the remote host.
func StateFilePath(rfs hostfs.FS) string {
	return rfs.ExpandPath("~/" + RemoteStateDirName + "/" + RemoteStateFileName)
}

// Load reads <remoteHome>/.skillflow/managed_state.json from the remote host.
// If the file does not exist yet, an empty initialized state is returned.
func Load(ctx context.Context, rfs hostfs.FS) (*domain.RemoteManagedState, error) {
	p := StateFilePath(rfs)
	data, err := rfs.ReadFile(ctx, p)
	if err != nil {
		if hostfs.IsNotExist(err) {
			return domain.NewEmptyManagedState(), nil
		}
		return nil, fmt.Errorf("read remote managed state %s: %w", p, err)
	}
	var st domain.RemoteManagedState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse remote managed state %s: %w", p, err)
	}
	st.EnsureMaps()
	return &st, nil
}

// Save writes managed_state.json atomically to the remote host, checking that
// the remote revision has not advanced since expectedRevision.
func Save(ctx context.Context, rfs hostfs.FS, st *domain.RemoteManagedState, expectedRevision int64) (*domain.RemoteManagedState, error) {
	current, err := Load(ctx, rfs)
	if err != nil {
		return nil, err
	}
	if expectedRevision >= 0 && current.Revision != expectedRevision {
		return nil, fmt.Errorf("%w: expected rev %d, remote has rev %d", domain.ErrRevisionConflict, expectedRevision, current.Revision)
	}

	st.EnsureMaps()
	st.Revision = current.Revision + 1
	st.UpdatedAt = time.Now().UTC()
	if hostName, err := os.Hostname(); err == nil && hostName != "" {
		st.UpdatedBy = hostName
	}

	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')

	p := StateFilePath(rfs)
	if err := rfs.WriteFileAtomic(ctx, p, data, 0644); err != nil {
		return nil, fmt.Errorf("write remote managed state %s: %w", p, err)
	}
	return st, nil
}

// Update performs a read-modify-write cycle on remote managed_state.json with
// automatic retry on revision conflict (up to 3 attempts).
func Update(ctx context.Context, rfs hostfs.FS, mutate func(st *domain.RemoteManagedState) error) (*domain.RemoteManagedState, error) {
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		st, err := Load(ctx, rfs)
		if err != nil {
			return nil, err
		}
		expectedRev := st.Revision
		if err := mutate(st); err != nil {
			return nil, err
		}
		saved, err := Save(ctx, rfs, st, expectedRev)
		if err == nil {
			return saved, nil
		}
		if attempt == maxAttempts-1 {
			return nil, err
		}
	}
	return nil, domain.ErrRevisionConflict
}

// Remove deletes <remoteHome>/.skillflow/managed_state.json on the remote host.
func Remove(ctx context.Context, rfs hostfs.FS) error {
	p := StateFilePath(rfs)
	err := rfs.Remove(ctx, p)
	if hostfs.IsNotExist(err) {
		return nil
	}
	return err
}
