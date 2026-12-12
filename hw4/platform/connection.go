package platform

import (
	"context"
	amqp "github.com/rabbitmq/amqp091-go"
	"time"
	"vyshmarket/events"
)

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func brokerChannel(ctx context.Context, url string) (*amqp.Connection, *amqp.Channel, error) {
	conn, err := amqp.DialConfig(url, amqp.Config{Heartbeat: 10 * time.Second, Dial: amqp.DefaultDial(5 * time.Second)})
	if err != nil {
		return nil, nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	for _, name := range []string{events.RequestQueue, events.ResultQueue} {
		_, err = ch.QueueDeclare(name+".dead", true, false, false, false, nil)
		if err == nil {
			_, err = ch.QueueDeclare(name, true, false, false, false, amqp.Table{"x-dead-letter-exchange": "", "x-dead-letter-routing-key": name + ".dead"})
		}
		if err != nil {
			ch.Close()
			conn.Close()
			return nil, nil, err
		}
	}
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-conn.NotifyClose(make(chan *amqp.Error, 1)):
		}
	}()
	return conn, ch, nil
}
