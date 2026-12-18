ARG DOCKER_IMAGE_PARENT
FROM golang:1.27.5-trixie AS golang
FROM $DOCKER_IMAGE_PARENT
VOLUME /builds/worker/checkouts

COPY --from=golang /usr/local/go /usr/local/go
# %ARG UV_VERSION
COPY --from=ghcr.io/astral-sh/uv:$UV_VERSION /uv /uvx /bin/
ENV GOPATH=/go PATH="/go/bin:/usr/local/go/bin:$PATH"
RUN apt-get update && \
    apt-get install -y --no-install-recommends build-essential && \
    rm -rf /var/lib/apt/lists/*
