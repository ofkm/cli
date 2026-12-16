set working-directory := '..'

[default]
[private]
list:
    @{{ just_executable() }} --justfile {{ justfile() }} --list build

all: go

# Build all Go packages and examples
go:
    go build ./...
