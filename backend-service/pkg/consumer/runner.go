package consumer

import (
	"context"
	"fmt"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Runner ties consumers to the Fx lifecycle. Call Add from an fx.Invoke, before the app starts.
type Runner interface {
	// Add runs c in its own goroutine from app start to app stop. Stop cancels c's context and
	// waits for Run to return. If Run fails or panics while the app is running, the error is
	// logged and the app shuts down.
	Add(c Consumer)
}

type runner struct {
	lc  fx.Lifecycle
	sd  fx.Shutdowner
	log *zap.Logger
}

func NewRunner(lc fx.Lifecycle, sd fx.Shutdowner, log *zap.Logger) Runner {
	return &runner{lc: lc, sd: sd, log: log}
}

func (r *runner) Add(c Consumer) {
	var (
		cancel context.CancelFunc
		done   = make(chan struct{})
	)
	r.lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			// The start context ends when start-up finishes, so the consumer gets its own.
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.Background())
			go func() {
				defer close(done)
				panicked, err := run(ctx, c)
				switch {
				case panicked != nil:
					r.log.Error("consumer panicked", zap.String("consumer", c.Name()),
						zap.Any("panic", panicked), zap.Stack("stack"))
				case err == nil || ctx.Err() != nil:
					return // normal stop, or the error came from our own cancellation
				default:
					r.log.Error("consumer stopped", zap.String("consumer", c.Name()), zap.Error(err))
				}
				_ = r.sd.Shutdown(fx.ExitCode(1))
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			cancel()
			select {
			case <-done:
				return nil
			case <-ctx.Done():
				return fmt.Errorf("consumer %s did not stop: %w", c.Name(), ctx.Err())
			}
		},
	})
}

// run calls c.Run and returns a panic's value instead of letting it crash the process.
func run(ctx context.Context, c Consumer) (panicked any, err error) {
	defer func() { panicked = recover() }()
	return nil, c.Run(ctx)
}
