FROM ubuntu:26.04
ARG VERSION
ARG DEB
COPY ${DEB} /tmp/zpool-status-exporter.deb
COPY packaging/test/check-deb.sh /check-deb.sh
RUN sh /check-deb.sh "${VERSION}" /tmp/zpool-status-exporter.deb
USER nobody
RUN zpool-status-exporter --version
