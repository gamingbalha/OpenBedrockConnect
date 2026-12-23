package core

import (
	"context"
	"time"

	"github.com/sandertv/go-raknet"
)

// queryTimeout bounds one status ping; a variable so tests can shorten it.
var queryTimeout = 2 * time.Second

// QueryStatus pings a real Bedrock server ("host:port") once and returns its
// status. The deadline comes from ctx.
func QueryStatus(ctx context.Context, address string) (Status, error) {
	b, err := raknet.PingContext(ctx, address)
	if err != nil {
		return Status{}, err
	}
	return ParseStatus(string(b))
}
