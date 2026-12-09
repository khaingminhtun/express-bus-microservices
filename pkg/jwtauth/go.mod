module github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth

go 1.26.0

require (
	github.com/golang-jwt/jwt/v5 v5.4.0
	github.com/khaingminhtun/express-bus-microservices/pkg/httpx v0.0.0
	github.com/redis/go-redis/v9 v9.24.1
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/khaingminhtun/express-bus-microservices/pkg/httpx => ../httpx
