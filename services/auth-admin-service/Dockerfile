FROM golang:1.26-alpine AS build
RUN apk add --no-cache ca-certificates
WORKDIR /src

COPY go.work go.work.sum ./
COPY pkg/ ./pkg/
COPY services/auth-admin-service/ ./services/auth-admin-service/

RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/auth-admin-service ./services/auth-admin-service/cmd/api

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/auth-admin-service /auth-admin-service
EXPOSE 4001
ENTRYPOINT ["/auth-admin-service"]
