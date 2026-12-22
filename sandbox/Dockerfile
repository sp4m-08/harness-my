FROM alpine:3.21

RUN apk add --no-cache \
    bash \
    coreutils \
    curl \
    git \
    ripgrep \
    python3 \
    py3-pip \
    python3-tkinter \
    py3-pillow \
    tk \
    xvfb \
    imagemagick \
    nodejs \
    npm \
    go

# Install Rust Token Killer (rtk) static Linux binary for sandbox command output compaction
RUN curl -fsSL https://github.com/rtk-ai/rtk/releases/download/v1.4.0/rtk-x86_64-unknown-linux-musl.tar.gz \
    | tar -xz -C /usr/local/bin \
    && chmod +x /usr/local/bin/rtk

# Create fixed non-root user matching --user 1000:1000
RUN addgroup -g 1000 sandbox && adduser -D -u 1000 -G sandbox sandbox \
    && mkdir -p /workspace && chown -R sandbox:sandbox /workspace

USER 1000:1000
WORKDIR /workspace
