FROM node:22-alpine AS build
WORKDIR /web
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/tsconfig.json frontend/index.html frontend/vite.config.ts ./
COPY frontend/dev/yandexOAuth.ts ./dev/
COPY frontend/src ./src
COPY frontend/public ./public
ENV VITE_DATA_MODE=prod VITE_API_BASE_URL=/api/v1
RUN npm run build

FROM nginx:1.31-alpine
COPY backend/deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /web/dist /usr/share/nginx/html
