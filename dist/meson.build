systemd = dependency('systemd', required: false)
if systemd.found()
  unitdir = systemd.get_variable(pkgconfig: 'systemd_system_unit_dir')
else
  unitdir = get_option('prefix') / 'lib/systemd/system'
endif

install_data('daikin-ac-webui.yaml',
  install_dir: get_option('sysconfdir') / 'daikin-ac-webui',
  install_mode: 'rw-r--r--',
  rename: 'config.yaml.example',
)

install_data('daikin-ac-webui.service',
  install_dir: unitdir,
  install_mode: 'rw-r--r--',
)
