FROM registry.opensuse.org/opensuse/tumbleweed:latest AS build-stage
RUN zypper install --no-recommends --auto-agree-with-product-licenses -y git go meson
#RUN git clone https://github.com/thkukuk/daikin-ac-webui
COPY . daikin-ac-webui
RUN cd daikin-ac-webui && rm -rf build && meson setup build && meson compile update -C build && meson compile tidy -C build && meson compile -C build

FROM registry.opensuse.org/opensuse/busybox:latest
LABEL maintainer="Thorsten Kukuk <kukuk@thkukuk.de>"

ARG BUILDTIME=
ARG VERSION=unreleased
LABEL org.opencontainers.image.title="A web UI to view and control Daikin air conditioners"
LABEL org.opencontainers.image.description="A container with a web UI to view and control Daikin air conditioners."
LABEL org.opencontainers.image.created=$BUILDTIME
LABEL org.opencontainers.image.version=$VERSION

COPY --from=build-stage /daikin-ac-webui/build/daikin-ac-webui /usr/local/bin
COPY entrypoint.sh /

EXPOSE 443/tcp

#HEALTHCHECK --interval=60s --timeout=15s \
#            CMD curl --fail http://localhost:8080/healthz || exit 1

CMD ["/usr/local/bin/daikin-ac-webui"]
