ARG DOCKER_IMAGE_PARENT
FROM $DOCKER_IMAGE_PARENT
VOLUME /builds/worker/checkouts

# %include .golangci-lint-version
ADD topsrcdir/.golangci-lint-version .
RUN apt-get update && \
    apt-get install -y --no-install-recommends curl && \
    rm -rf /var/lib/apt/lists/* && \
    curl -fsSL https://golangci-lint.run/install.sh -o /tmp/install.sh && \
    sh /tmp/install.sh -b /go/bin v$(cat .golangci-lint-version) && \
    rm /tmp/install.sh
