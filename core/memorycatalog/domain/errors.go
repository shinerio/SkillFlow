package domain

import "errors"

var (
	ErrModuleNotFound    = errors.New("module memory not found")
	ErrModuleExists      = errors.New("module memory already exists")
	ErrInvalidModuleName = errors.New("invalid module memory name")
)
