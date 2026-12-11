##
# Build /app

# Gather just the dependency manifests. The build stage copies them in by
# content, so its install layer stays cached until dependencies change, even
# though this stage reruns on every source change.
FROM node:26.15.0 AS manifests
COPY . /src
WORKDIR /src
RUN mkdir /manifests && cp --parents \
    package.json pnpm-lock.yaml pnpm-workspace.yaml \
    db/package.json libraries/*/package.json services/*/package.json \
    infrastructure/tooling/package.json \
    ui/package.json ui/pnpm-lock.yaml ui/pnpm-workspace.yaml \
    clients/client/package.json clients/client/pnpm-lock.yaml \
    /manifests/

FROM node:26.15.0 AS build

RUN npm install -g pnpm@12.29.0

# install dependencies before copying the source, so source changes reuse this
# layer; clients/client is installed here rather than by the root preinstall
# script, and the services do not need the infrastructure/tooling dependencies
WORKDIR /base/app
COPY --from=manifests /manifests /base/app
RUN cd /base/app/clients/client && pnpm install --frozen-lockfile --prod && \
    cd /base/app && pnpm install --frozen-lockfile --prod --ignore-scripts --filter '!@taskcluster/tooling' && \
    cd /base/app/ui && pnpm install --frozen-lockfile

# copy the repository into the image, including the entrypoint
COPY . /base/app
RUN chmod +x entrypoint

# Write out the DockerFlow-compatible version.json file
ARG DOCKER_FLOW_VERSION
RUN if [ -n "${DOCKER_FLOW_VERSION}" ]; then \
    echo "${DOCKER_FLOW_VERSION}" > version.json; \
else \
    echo \{\"version\": \"118.1.0\", \"commit\": \"local\", \"source\": \"https://github.com/taskcluster/taskcluster\", \"build\": \"NONE\"\} > version.json; \
fi

# Build the UI and discard everything else in that directory
WORKDIR /base/app/ui
RUN pnpm build
WORKDIR /base/app

# clean up some unnecessary and potentially large stuff
RUN /bin/bash -c "\
    rm -rf .git; \
    rm -rf clients/client-{go,py,web,test}; \
    rm -rf {services,libraries}/*/test; \
    rm -rf db/test db/versions; \
    rm -rf ui/node_modules ui/src ui/test; \
    "

##
# build the final image

FROM node:26.15.0-alpine AS image
RUN apk --no-cache add --update bash nginx nginx-mod-http-brotli
# the entrypoint runs package.json scripts with pnpm. node_modules holds only
# production dependencies, so stop pnpm from reinstalling before each script
RUN npm install -g pnpm@12.29.0 && npm cache clean --force
ENV PNPM_CONFIG_VERIFY_DEPS_BEFORE_RUN=false
COPY --from=build --chown=1000:1000 /base/app /app
ENV HOME=/app
WORKDIR /app

# Create /references directory for references service with proper ownership
RUN mkdir -p /references && chown 1000:1000 /references

# Allow nginx to write its default log path when running as non-root
RUN mkdir -p /var/lib/nginx/logs && chown -R 1000:1000 /var/lib/nginx

# use non-root, node user
# https://github.com/nodejs/docker-node/blob/main/docs/BestPractices.md#non-root-user
USER 1000

ENTRYPOINT ["/app/entrypoint"]
