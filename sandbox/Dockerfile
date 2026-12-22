FROM alpine:3.21

RUN apk add --no-cache \
    bash \
    coreutils \
    git \
    ripgrep \
    python3 \
    py3-pip \
    python3-tkinter \
    tk \
    xvfb-run \
    nodejs \
    npm \
    go

# Create fixed non-root user matching --user 1000:1000
RUN addgroup -g 1000 sandbox && adduser -D -u 1000 -G sandbox sandbox \
    && mkdir -p /workspace && chown -R sandbox:sandbox /workspace

USER 1000:1000
WORKDIR /workspace
