package nats

import (
	"time"

	"github.com/nats-io/nats.go"
)

type Client struct {
	Conn      *nats.Conn
	JetStream nats.JetStreamContext
}

func Connect(url string) (*Client, error) {
	conn, err := nats.Connect(
		url,
		nats.Timeout(5*time.Second),
		nats.MaxReconnects(10),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		return nil, err
	}

	js, err := conn.JetStream()
	if err != nil {
		conn.Close()
		return nil, err
	}

	return &Client{
		Conn:      conn,
		JetStream: js,
	}, nil
}

func (c *Client) Close() {
	if c != nil && c.Conn != nil {
		c.Conn.Drain()
	}
}
