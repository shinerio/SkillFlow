package adapters

import (
	"sort"

	"github.com/shinerio/skillflow/core/mcpcatalog/app/port/gateway"
	"github.com/shinerio/skillflow/core/mcpcatalog/domain"
)

type reconcilePlan struct {
	ToWrite        []domain.ResolvedMCPServer
	ToDelete       []string
	NextManaged    []string
	Conflicts      []string
	HasFileChanges bool
}

func buildReconcilePlan(existingNames map[string]bool, req gateway.ApplyRequest) reconcilePlan {
	prevManagedSet := toSet(req.PrevManaged)
	preserveSet := toSet(req.PreserveManaged)
	forceSet := toSet(req.ForceOverwrite)

	desiredByName := make(map[string]domain.ResolvedMCPServer, len(req.Desired))
	desiredOrder := make([]domain.ResolvedMCPServer, 0, len(req.Desired))
	for _, srv := range req.Desired {
		if _, dup := desiredByName[srv.Name]; dup {
			desiredByName[srv.Name] = srv
			continue
		}
		desiredByName[srv.Name] = srv
		desiredOrder = append(desiredOrder, srv)
	}
	sort.Slice(desiredOrder, func(i, j int) bool {
		return desiredOrder[i].Name < desiredOrder[j].Name
	})

	nextManagedSet := map[string]bool{}
	toDeleteSet := map[string]bool{}
	var toWrite []domain.ResolvedMCPServer
	var conflicts []string

	switch req.Operation {
	case gateway.ApplyOperationTakeover:
		for existing := range existingNames {
			if _, keep := desiredByName[existing]; !keep {
				toDeleteSet[existing] = true
			}
		}
		for _, srv := range desiredOrder {
			toWrite = append(toWrite, desiredByName[srv.Name])
			nextManagedSet[srv.Name] = true
		}

	case gateway.ApplyOperationReconcile:
		for managed := range prevManagedSet {
			if _, wanted := desiredByName[managed]; wanted {
				continue
			}
			if preserveSet[managed] {
				if existingNames[managed] {
					nextManagedSet[managed] = true
				}
				continue
			}
			if existingNames[managed] {
				toDeleteSet[managed] = true
			}
		}
		for _, srv := range desiredOrder {
			actual := desiredByName[srv.Name]
			if existingNames[actual.Name] && !prevManagedSet[actual.Name] && !req.ForceAll && !forceSet[actual.Name] {
				conflicts = append(conflicts, actual.Name)
				continue
			}
			toWrite = append(toWrite, actual)
			nextManagedSet[actual.Name] = true
		}

	default: // ApplyOperationUpsert
		for managed := range prevManagedSet {
			if existingNames[managed] {
				nextManagedSet[managed] = true
			}
		}
		for _, srv := range desiredOrder {
			actual := desiredByName[srv.Name]
			if existingNames[actual.Name] && !prevManagedSet[actual.Name] && !req.ForceAll && !forceSet[actual.Name] {
				conflicts = append(conflicts, actual.Name)
				continue
			}
			toWrite = append(toWrite, actual)
			nextManagedSet[actual.Name] = true
		}
	}

	toDelete := sortedKeys(toDeleteSet)
	nextManaged := sortedKeys(nextManagedSet)
	sort.Strings(conflicts)

	return reconcilePlan{
		ToWrite:        toWrite,
		ToDelete:       toDelete,
		NextManaged:    nextManaged,
		Conflicts:      conflicts,
		HasFileChanges: len(toWrite) > 0 || len(toDelete) > 0,
	}
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, s := range items {
		if s != "" {
			out[s] = true
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
