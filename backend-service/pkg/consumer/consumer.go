// Package consumer runs long-lived background work (stream readers, tickers) under the Fx
// lifecycle, so every goroutine has an owner that starts it, stops it and waits for it.
package consumer

//go:generate go tool mockgen -source=consumer.go -destination=mocks/consumer_mock.go -package=mocks
//go:generate go tool mockgen -destination=mocks/shutdowner_mock.go -package=mocks go.uber.org/fx Shutdowner

import "context"

// Consumer is one piece of background work. Run blocks until ctx is cancelled or the work
// fails; returning ctx's error after cancellation is a normal stop.
type Consumer interface {
	Name() string
	Run(ctx context.Context) error
}
