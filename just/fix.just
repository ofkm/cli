set working-directory := '..'

[default]
[private]
list:
    @{{ just_executable() }} --justfile {{ justfile() }} --list fix

# Apply go fix to Go packages
all: go

go:
    go fix ./...
