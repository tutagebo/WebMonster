FROM node:22-alpine AS frontend
ARG VITE_OPERATOR_CONTACT=""
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
ENV VITE_OPERATOR_CONTACT=$VITE_OPERATOR_CONTACT
RUN npm run build

# Used only by the tests target; normal runtime builds do not depend on this stage.
FROM frontend AS frontend-tests
RUN npm test

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /maintenance ./cmd/maintenance && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /healthcheck ./cmd/healthcheck

FROM golang:1.25-alpine AS tests
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY frontend/public /src/frontend/public
COPY --from=frontend-tests /src/frontend/dist /src/frontend/dist
CMD ["go", "test", "./...", "-v", "-count=1"]

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /server /healthcheck /maintenance /app/
COPY backend/data /app/data
COPY --from=frontend /src/frontend/dist /app/frontend
USER app
EXPOSE 8081
ENTRYPOINT ["/app/server"]
