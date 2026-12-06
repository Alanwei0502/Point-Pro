// Package apigen 放由 openapi.yaml 產生的程式碼，請不要手動修改 *.gen.go。
package apigen

//go:generate go tool oapi-codegen -config ../../oapi-codegen.yaml ../../openapi.yaml
