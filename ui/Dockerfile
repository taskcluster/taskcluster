FROM node:26.15.1

WORKDIR /app/ui
COPY pnpm-lock.yaml pnpm-workspace.yaml package.json ./

RUN npm install -g corepack@0.37.0 && \
  rm -rf "$HOME/.npm" && \
  pnpm install --frozen-lockfile

COPY . ./

ENV PATH="/app/ui/node_modules/.bin:${PATH}"

ENTRYPOINT [ "pnpm" ]
CMD [ "start:docker" ]
