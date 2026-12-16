set working-directory := '..'

[default]
[private]
list:
    @{{ just_executable() }} --justfile {{ justfile() }} --list lint

all: go

# Lint Go packages with golangci-lint
go:
    golangci-lint run -c .golangci.yml ./...
