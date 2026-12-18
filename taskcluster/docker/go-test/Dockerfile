FROM golang:1.27.5-trixie AS golang
FROM debian:trixie-slim
VOLUME /builds/worker/checkouts
COPY --from=golang /usr/local/go /usr/local/go
ENV GOPATH=/go HOME=/builds/worker PATH="/go/bin:/usr/local/go/bin:$PATH"
# Race builds use cgo. The client credential helper uses Python.
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates gcc libc6-dev git python3 && \
    rm -rf /var/lib/apt/lists/*

CMD ["/bin/bash", "--login"]
