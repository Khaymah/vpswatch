FROM gcr.io/distroless/static-debian12@sha256:d75cdd72874d4790092fcb1b058493ecf6bb5bf2b2b897045b00ff01d91843f2
ARG TARGETARCH
COPY bin/linux-${TARGETARCH}/vpswatch-agent bin/linux-${TARGETARCH}/vpswatch /usr/local/bin/
COPY deploy/docker/config.yaml /etc/vpswatch/config.yaml
ENV VPSWATCH_CONFIG=/etc/vpswatch/config.yaml
ENTRYPOINT ["/usr/local/bin/vpswatch-agent"]
