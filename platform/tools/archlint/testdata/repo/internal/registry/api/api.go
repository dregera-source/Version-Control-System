package api

import (
	"example.test/repo/internal/core"           // разрешено
	"example.test/repo/internal/registry/store" // api
	"example.test/repo/internal/source/api"     // разрешено: api → api
)
