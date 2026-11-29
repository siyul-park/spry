module github.com/siyul-park/spry/benchmarks

go 1.26.2

require (
	github.com/siyul-park/minivm v0.0.0-20261128130836-dc310dc2cba1
	github.com/siyul-park/spry v0.0.0
	github.com/stretchr/testify v1.12.1
)

require (
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/siyul-park/spry => ../
