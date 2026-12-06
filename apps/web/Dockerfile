# syntax=docker/dockerfile:1

# ---- 安裝依賴：只複製 lockfile，套件沒變時這一層會被快取 ----
FROM node:26-alpine AS deps
RUN npm install -g pnpm@10.8.1
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

# ---- 建置：產生 .next/standalone ----
FROM node:26-alpine AS build
RUN npm install -g pnpm@10.8.1
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ENV NEXT_TELEMETRY_DISABLED=1
RUN pnpm build

# ---- 執行：只放 standalone 輸出，不含原始碼與 devDependencies ----
FROM node:26-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0

# standalone 不包含 public 與 .next/static，要自己複製（之後改由 CloudFront 快取）。
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=build --chown=node:node /app/public ./public

USER node
EXPOSE 3000
CMD ["node", "server.js"]
