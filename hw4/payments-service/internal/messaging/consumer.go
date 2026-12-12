package messaging

import (
	"vyshmarket/events"
	"vyshmarket/payments-service/internal/service"
	"vyshmarket/platform"
)

func Consumer(app *service.Service) platform.Consumer {
	return platform.Consumer{Queue: events.RequestQueue, Kind: events.PaymentRequested, Handle: app.Pay}
}
