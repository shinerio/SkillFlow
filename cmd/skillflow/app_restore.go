package main

import (
	"github.com/shinerio/skillflow/core/orchestration"
	"github.com/shinerio/skillflow/core/platform/upgrade"
)

type cloudRestoreState = orchestration.RestoreState

func (a *App) captureCloudRestoreState() cloudRestoreState {
	state, err := a.newOrchestrationService().CaptureRestoreState(a.ctx)
	if err != nil {
		a.logErrorf("capture restore state failed: %v", err)
		return cloudRestoreState{
			InstalledSkills: map[string]orchestration.RestoreSkillSnapshot{},
			StarredRepoURLs: map[string]struct{}{},
		}
	}
	return state
}

func (a *App) handleRestoredCloudState(before cloudRestoreState, source string) error {
	if err := upgrade.Run(a.dataDir()); err != nil {
		a.logErrorf("post-restore upgrade cutover failed: source=%s err=%v", source, err)
	}
	a.reloadStateFromDisk()

	_, err := a.newOrchestrationService().CompensateRestore(a.ctx, orchestration.RestoreCompensationCommand{
		Before:   before,
		Source:   source,
		ProxyURL: a.gitProxyURL(),
	})
	a.syncMCPAutoPushAgents()
	a.applyPersonasAfterRestore()
	return err
}
