package core

import (
	"fmt"

	"example.test/repo/adapters/git"          // wiring
	"example.test/repo/internal/registry/api" // core
)

var _ = fmt.Sprint
