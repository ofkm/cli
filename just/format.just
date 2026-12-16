set working-directory := '..'

[default]
[private]
list:
    @{{ just_executable() }} --justfile {{ justfile() }} --list format

# Format every workspace
[arg('check', long, value='--check')]
[parallel]
all check='': (go check) (just check)

# Go code with the formatters configured in .golangci.yml
[arg('check', long, value='--check')]
go check='':
    golangci-lint fmt -c .golangci.yml {{ if check != '' { '--diff' } else { '' } }} ./...

# Root Justfile and its modules
[arg('check', long, value='--check')]
[script('bash')]
just check='':
    set -euo pipefail
    for file in Justfile just/*.just; do
        just --fmt {{ check }} --justfile "$file"
    done
