module github.com/siyul-park/spry/benchmarks

go 1.26.2

require (
	github.com/siyul-park/minivm v0.0.0-20261129133055-4de67f5250db
	github.com/siyul-park/spry v0.0.0
	github.com/stretchr/testify v1.12.1
)

require (
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/siyul-park/spry => ../
