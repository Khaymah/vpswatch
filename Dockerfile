FROM gcr.io/distroless/static-debian12:latest
ARG TARGETARCH
COPY bin/linux-${TARGETARCH}/vpswatch-agent bin/linux-${TARGETARCH}/vpswatch /usr/local/bin/
COPY deploy/docker/config.yaml /etc/vpswatch/config.yaml
ENV VPSWATCH_CONFIG=/etc/vpswatch/config.yaml
ENTRYPOINT ["/usr/local/bin/vpswatch-agent"]
