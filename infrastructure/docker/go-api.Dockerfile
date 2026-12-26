FROM golang:1.26-alpine AS build
WORKDIR /src
COPY backend/go-api/go.mod backend/go-api/go.sum ./
RUN go mod download
COPY backend/go-api ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/go-api ./cmd/api

FROM alpine:3.21
RUN addgroup -S app && adduser -S -G app app
COPY --from=build /out/go-api /usr/local/bin/go-api
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/go-api"]
