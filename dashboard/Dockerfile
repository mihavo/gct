FROM node:26.15.1-alpine AS deps

WORKDIR /src

COPY package.json pnpm-lock.yaml ./
RUN npm install --global "$(node -p 'require("./package.json").packageManager')"
RUN pnpm install --prod --frozen-lockfile

FROM deps AS build

RUN pnpm install --frozen-lockfile

COPY . .
RUN pnpm build

FROM node:26.15.1-alpine

WORKDIR /app

COPY package.json ./
COPY --from=deps /src/node_modules ./node_modules
COPY --from=build /src/dist ./dist
COPY server ./server

ENV HOST=0.0.0.0

USER node

ENTRYPOINT ["node", "server/main.ts"]
