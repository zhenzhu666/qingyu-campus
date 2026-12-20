FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api/ api/
COPY internal/ internal/
COPY logic-service/ logic-service/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app ./logic-service/cmd/logic

FROM alpine:3.23
RUN apk add --no-cache ca-certificates poppler-utils
COPY --from=build /app /app
ENV LOGIC_ADDR=:50051 SECRET_DIR=/run/secrets
EXPOSE 50051
ENTRYPOINT ["/app"]
