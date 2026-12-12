package provider

import backupdomain "github.com/shinerio/skillflow/core/backup/domain"

type Factory func() backupdomain.CloudProvider

var factories []Factory

func RegisterProviderFactory(factory Factory) {
	factories = append(factories, factory)
}

func RegisteredProviderFactories() []Factory {
	return append([]Factory(nil), factories...)
}
