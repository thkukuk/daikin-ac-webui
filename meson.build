project(
  'daikin-ac-webui',
  meson_version : '>= 0.61.0',
  default_options : [
                  'prefix=/usr',
                  'sysconfdir=/etc',
                  'localstatedir=/var'],
  license : ['Apache-2.0'],
  version : '1.1',
)

go = find_program('go')

source_root = meson.project_source_root()

go_env = environment()
go_env.set('GOFLAGS', '')
# Builds run with build_always_stale, so 'meson install' re-invokes 'go
# build' even when already compiled. Under 'sudo meson install', ninja runs
# with privileges dropped to the invoking user but $HOME still set to
# root's, so Go's default $HOME-derived cache path is unwritable. Pin
# GOCACHE inside the build directory instead, which the invoking user owns
# regardless of $HOME.
go_env.set('GOCACHE', meson.project_build_root() / 'go-cache')

version_ldflags = '-X github.com/thkukuk/daikin-ac-webui/internal/version.Name=' + meson.project_name() + ' -X github.com/thkukuk/daikin-ac-webui/internal/version.Version=' + meson.project_version()

daikin_ui = custom_target('daikin-ac-webui',
  output: 'daikin-ac-webui',
  command: [go, '-C', source_root, 'build', '-buildmode=pie',
            '-ldflags', version_ldflags,
            '-o', meson.current_build_dir() / 'daikin-ac-webui', './cmd/daikin-ac-webui'],
  env: go_env,
  build_always_stale: true,
  build_by_default: true,
  install: true,
  install_dir: get_option('bindir'),
  install_mode: 'rwxr-xr-x',
)

test('go test', go,
  args: ['-C', source_root, 'test', './...'],
  env: go_env,
)

run_target('fmt', command: [go, '-C', source_root, 'fmt', './...'], env: go_env)
run_target('tidy', command: [go, '-C', source_root, 'mod', 'tidy'], env: go_env)
run_target('update', command: [go, '-C', source_root, 'get', '-v', '-u', './...'], env: go_env)

subdir('dist')
