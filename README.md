# daikin-ac-webui

A web UI to view and control Daikin air conditioners, built on
[daikin-gomod](https://github.com/thkukuk/daikin-gomod). Serves an HTTPS,
password-protected, htmx-based dashboard to switch units on/off and set
temperature, operating mode and fan speed.

## Features

* Static device list and/or UDP discovery on the local network
* Single shared login (username + bcrypt password hash), session cookie,
  CSRF protection, login throttling
* HTTPS via a user-supplied certificate/key, or a self-signed one generated
  on demand
* Single, dependency-free Go binary; no JavaScript build step (vendored
  [htmx](https://htmx.org))

## Configuration

See [`dist/daikin-ac-webui.yaml`](dist/daikin-ac-webui.yaml) for an annotated example.
Generate the password hash with:

```console
$ daikin-ac-webui genpasswd
```

If you don't have a certificate for `tls.cert`/`tls.key` yet, generate a
self-signed one (browsers will show a one-time trust warning for it):

```console
$ daikin-ac-webui gencert --host daikin.example.lan --host 192.168.1.10
```

### Running behind a reverse proxy

To make the UI reachable below a subpath of a reverse proxy, e.g.
`https://proxy.example.com/daikin/`, set `basePath: /daikin`. The proxy may
forward the full path or strip the prefix. With
[mws](https://github.com/thkukuk/mws) this looks like:

```yaml
revproxy:
  - urlpath: /daikin/
    target: https://daikin-ac-webui:8443
    stripprefix: true   # optional, both settings work
```

## Build

```console
$ meson setup build
$ meson compile -C build
$ meson test -C build
```

## Run

```console
$ ./build/daikin-ac-webui --config /etc/daikin-ac-webui/config.yaml
```
