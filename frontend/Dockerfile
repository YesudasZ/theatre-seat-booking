# Stage 1: build the static files. Node is needed only here, not at run time.
FROM node:26-alpine AS build
WORKDIR /app

# The two package files go in before the source, so this layer and the install
# below come from the cache until a dependency changes.
COPY package.json package-lock.json ./

# "npm ci" installs exactly the versions in package-lock.json and fails if the
# two files disagree, so every build gets the same packages.
RUN npm ci

COPY . .
RUN npm run build

# Stage 2: nginx and the built files only. Node and node_modules stay behind in
# stage 1, which keeps the final image small.
FROM nginx:1.31-alpine

# Replaces the image's default site with ours (the /api proxy and the
# single-page-app fallback).
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html

# No CMD: the nginx image already starts nginx in the foreground on port 80.
