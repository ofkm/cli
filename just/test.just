set working-directory := '..'

[default]
[private]
list:
    @{{ just_executable() }} --justfile {{ justfile() }} --list test

all: go

# Run Go tests with race detector and coverage
go *flags: (_go flags)

[positional-arguments]
[script('bash')]
_go *flags:
    set -euo pipefail
    if [ -n "${GO_JUNIT_REPORT_FILE:-}" ]; then
        mkdir -p "$(dirname "$GO_JUNIT_REPORT_FILE")"
        go test -json "$@" ./... -race -coverprofile=coverage.txt -covermode=atomic -v 2>&1 | go run github.com/jstemmer/go-junit-report/v2@v2.1.0 -parser gojson -set-exit-code -out "$GO_JUNIT_REPORT_FILE"
    else
        go test "$@" ./... -race -coverprofile=coverage.txt -covermode=atomic -v
    fi
