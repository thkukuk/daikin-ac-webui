#!/bin/bash

set -e

VERSION=$(grep -oP "^\s*version\s*:\s*'\K[^']+" meson.build)
VER=( ${VERSION//./ } )

run0 podman pull registry.opensuse.org/opensuse/busybox:latest
run0 podman build --rm --no-cache --build-arg VERSION="${VERSION}" --build-arg BUILDTIME=$(date +%Y-%m-%dT%TZ) -t daikin-ac-webui .
run0 podman tag localhost/daikin-ac-webui thkukuk/daikin-ac-webui:"${VERSION}"
run0 podman tag localhost/daikin-ac-webui thkukuk/daikin-ac-webui:latest
run0 podman tag localhost/daikin-ac-webui thkukuk/daikin-ac-webui:"${VER[0]}"
run0 podman tag localhost/daikin-ac-webui thkukuk/daikin-ac-webui:"${VER[0]}.${VER[1]}"
