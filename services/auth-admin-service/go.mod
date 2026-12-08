module github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service

go 1.26.0

require (
	github.com/khaingminhtun/express-bus-microservices/pkg/events v0.0.0
	github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth v0.0.0
	github.com/khaingminhtun/express-bus-microservices/pkg/outbox v0.0.0
	github.com/khaingminhtun/express-bus-microservices/pkg/storage v0.0.0
)

replace (
	github.com/khaingminhtun/express-bus-microservices/pkg/events => ../../pkg/events
	github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth => ../../pkg/jwtauth
	github.com/khaingminhtun/express-bus-microservices/pkg/outbox => ../../pkg/outbox
	github.com/khaingminhtun/express-bus-microservices/pkg/storage => ../../pkg/storage
)
