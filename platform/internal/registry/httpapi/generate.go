// Package httpapi содержит HTTP-слой, сгенерированный из api/openapi/registry.yaml.
// Код в registry.gen.go сгенерирован; не редактируйте его вручную.
package httpapi

//go:generate go tool oapi-codegen -config oapi.yaml ../../../api/openapi/registry.yaml
