ARG BASE=taskcluster/taskcluster
FROM ${BASE}
USER root
RUN npm install --global nodemon && rm -rf "$HOME/.npm"
USER 1000
RUN pnpm install --frozen-lockfile --store-dir /tmp/pnpm-store && rm -rf /tmp/pnpm-store
