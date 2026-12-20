FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api/ api/
COPY internal/ internal/
COPY web/ web/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app ./web/cmd/web

FROM scratch
COPY --from=build /app /app
ENV WEB_ADDR=:8080 SECRET_DIR=/run/secrets
EXPOSE 8080
ENTRYPOINT ["/app"]
