[default]
_list:
    @{{ just_executable() }} --list

# Build packages: go, all
[group('build')]
mod build 'just/build.just'

# Run tests: go, all
[group('checks')]
mod test 'just/test.just'

# Format: go, just, all. Add --check to verify.
[group('checks')]
mod format 'just/format.just'

# Lint: go, all
[group('checks')]
mod lint 'just/lint.just'

# Apply go fix: go, all
[group('checks')]
mod fix 'just/fix.just'

# Repository maintenance: clean
[group('maintenance')]
mod repo 'just/repo.just'
