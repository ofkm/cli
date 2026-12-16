set working-directory := '..'

[default]
[private]
list:
    @{{ just_executable() }} --justfile {{ justfile() }} --list repo

# Remove coverage artifacts and Go build/test caches
[script('bash')]
clean:
    set -euo pipefail
    rm -f coverage.txt
    go clean -cache -testcache

    gotmp="$(go env GOTMPDIR)"
    if [ -n "$gotmp" ]; then
        find "$gotmp" -mindepth 1 -delete
    fi
