FROM node:26.15.1

WORKDIR /app/ui
COPY pnpm-lock.yaml pnpm-workspace.yaml package.json ./

RUN npm install -g pnpm@12.30.1 && \
  pnpm install --frozen-lockfile

COPY . ./

ENV PATH="/app/ui/node_modules/.bin:${PATH}"

ENTRYPOINT [ "pnpm" ]
CMD [ "start:docker" ]
