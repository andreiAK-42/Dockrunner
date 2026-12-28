FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# URL бэкенда вшивается на этапе сборки (браузер ходит в API напрямую).
# Пишем его в .env.production, чтобы Vite гарантированно подхватил значение
# именно из build-arg, а не из process.env.
ARG VITE_API_URL=http://localhost:8080
ARG VITE_KEYCLOAK_URL=http://localhost:8082
ARG VITE_BESZEL_URL=http://localhost:8090
ARG VITE_DOZZLE_URL=http://localhost:8081
RUN printf 'VITE_API_URL=%s\nVITE_KEYCLOAK_URL=%s\nVITE_BESZEL_URL=%s\nVITE_DOZZLE_URL=%s\n' \
  "$VITE_API_URL" "$VITE_KEYCLOAK_URL" "$VITE_BESZEL_URL" "$VITE_DOZZLE_URL" > .env.production
RUN npm run build

FROM nginx:alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80

