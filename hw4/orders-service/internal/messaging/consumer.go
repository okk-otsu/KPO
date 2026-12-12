package messaging

import (
	"vyshmarket/events"
	"vyshmarket/orders-service/internal/service"
	"vyshmarket/platform"
)

func Consumer(app *service.Service) platform.Consumer {
	return platform.Consumer{Queue: events.ResultQueue, Kind: events.PaymentCompleted, Handle: app.Complete}
}
