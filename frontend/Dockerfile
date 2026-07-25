# ---- build stage ------------------------------------------------------------
FROM node:22-alpine AS build
WORKDIR /app

# Install dependencies first so the layer caches across source edits. `npm ci`
# installs exactly what package-lock.json pins, so image builds are reproducible.
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .

# Vite inlines VITE_* at build time; compose passes the API base URL in.
ARG VITE_API_URL=http://localhost:8080/api/v1
ENV VITE_API_URL=$VITE_API_URL
RUN npm run build

# ---- test stage -------------------------------------------------------------
# Reuses the build stage so `make test` needs no Node toolchain on the host.
FROM build AS test
CMD ["npx", "tsc", "--noEmit"]

# ---- runtime stage ----------------------------------------------------------
FROM nginx:alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
