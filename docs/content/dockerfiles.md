Copy the one that fits into your project and save it as `Dockerfile`. berth sends the whole image to the server, so these use small base images and leave out what only the build needs.

Add a `.dockerignore` next to it, or your secrets and gigabytes of packages end up in the image:

```text
.git
.env*
node_modules
```

## Node

```dockerfile
FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production
COPY package*.json ./
RUN npm ci
COPY . .
USER node
EXPOSE 3000
CMD ["node", "server.js"]
```

## SvelteKit

For `@sveltejs/adapter-node`. If every page can be prerendered, use `adapter-static` and deploy [only the files](/docs/deploying/#a-folder-of-files).

```dockerfile
FROM node:24-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build && npm prune --omit=dev

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production
COPY --from=build /app/package.json ./
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/build ./build
USER node
EXPOSE 3000
CMD ["node", "build"]
```

Tell the app its address, or it refuses forms:

```sh
berth env set blog ORIGIN=https://blog.example.com
```

## Go

```dockerfile
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /app .

FROM alpine:3
COPY --from=build /app /app
USER nobody
EXPOSE 8080
CMD ["/app"]
```

## Python

For FastAPI, with `fastapi` and `uvicorn` in `requirements.txt`:

```dockerfile
FROM python:3.14-slim
WORKDIR /app
ENV PYTHONUNBUFFERED=1
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY . .
USER nobody
EXPOSE 8000
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8000"]
```
