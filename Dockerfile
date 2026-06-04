# Node.js application image (official image tags: https://hub.docker.com/_/node)
# Adjust NODE_VERSION and paths to match your app.

ARG NODE_VERSION=20-alpine
FROM user_image
FROM user_our_base_image

WORKDIR /app

# Install dependencies first (better layer caching when only source changes).
COPY package.json package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci --omit=dev; else npm install --omit=dev; fi

FROM node:${NODE_VERSION} AS runner

WORKDIR /app

ENV NODE_ENV=production

COPY --from=deps /app/node_modules ./node_modules
COPY . .

# Run as non-root (node user exists in official images).
USER node

EXPOSE 3000

# Replace with your entrypoint: e.g. "server.js", "dist/main.js", or npm start.
CMD ["node", "index.js"]
