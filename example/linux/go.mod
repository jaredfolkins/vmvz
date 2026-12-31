module github.com/jaredfolkins/vmvz/example/linux

go 1.26.0

replace github.com/jaredfolkins/vmvz => ../../

require (
	github.com/jaredfolkins/vmvz v0.0.0-00010101000000-000000000000
	github.com/pkg/term v1.1.0
	golang.org/x/sys v0.51.0
)

require (
	github.com/ebitengine/purego v0.11.3 // indirect
	golang.org/x/mod v0.43.0 // indirect
)
