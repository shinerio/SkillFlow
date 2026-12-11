package domain

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrInvalidServerName   = errors.New("invalid MCP server name")
	ErrInvalidTransport    = errors.New("invalid MCP transport type")
	ErrMissingCommand      = errors.New("stdio MCP server requires a command")
	ErrMissingURL          = errors.New("remote MCP server requires a valid http/https URL")
	ErrServerNotFound      = errors.New("MCP server not found")
	ErrServerAlreadyExists = errors.New("MCP server already exists")
)

type SecretKind string

const (
	SecretKindEnv    SecretKind = "env"
	SecretKindHeader SecretKind = "header"
)

type MissingSecretItem struct {
	ServerName string     `json:"serverName"`
	Kind       SecretKind `json:"kind"`
	Key        string     `json:"key"`
}

type MissingSecretsError struct {
	Items []MissingSecretItem `json:"items"`
}

func (e *MissingSecretsError) Error() string {
	if e == nil || len(e.Items) == 0 {
		return "MCP server has unconfigured local secrets"
	}
	byServer := make(map[string][]string)
	order := make([]string, 0, len(e.Items))
	for _, item := range e.Items {
		if _, ok := byServer[item.ServerName]; !ok {
			order = append(order, item.ServerName)
		}
		byServer[item.ServerName] = append(byServer[item.ServerName], fmt.Sprintf("%s:%s", item.Kind, item.Key))
	}
	parts := make([]string, 0, len(order))
	for _, srv := range order {
		parts = append(parts, fmt.Sprintf("%s (%s)", srv, strings.Join(byServer[srv], ", ")))
	}
	return "missing required local secrets before push: " + strings.Join(parts, "; ")
}
