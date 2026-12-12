export interface AgentSyncPanelState {
  expanded: boolean
  normalExpanded: boolean
}

export function createAgentSyncPanelState(): AgentSyncPanelState {
  return {
    expanded: false,
    normalExpanded: false,
  }
}

export function toggleAgentSyncPanel(
  state: AgentSyncPanelState,
  isBatchMode: boolean,
): AgentSyncPanelState {
  const nextExpanded = !state.expanded
  return {
    expanded: nextExpanded,
    normalExpanded: isBatchMode ? state.normalExpanded : nextExpanded,
  }
}

export function syncAgentSyncPanelForBatchMode(
  state: AgentSyncPanelState,
  isBatchMode: boolean,
): AgentSyncPanelState {
  const nextExpanded = isBatchMode ? true : state.normalExpanded
  if (state.expanded === nextExpanded) {
    return state
  }
  return {
    ...state,
    expanded: nextExpanded,
  }
}

export function collapseAgentSyncPanelOnScroll(
  state: AgentSyncPanelState,
  isBatchMode: boolean,
  scrollTop: number,
  threshold = 24,
): AgentSyncPanelState {
  if (isBatchMode || !state.expanded || scrollTop <= threshold) {
    return state
  }
  return {
    expanded: false,
    normalExpanded: false,
  }
}
