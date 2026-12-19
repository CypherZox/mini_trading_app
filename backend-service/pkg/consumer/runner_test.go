package consumer_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/consumer"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/consumer/mocks"
	"go.uber.org/fx/fxtest"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type fixture struct {
	lc   *fxtest.Lifecycle
	sd   *mocks.MockShutdowner
	logs *observer.ObservedLogs
	r    consumer.Runner
	ctrl *gomock.Controller
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	core, logs := observer.New(zapcore.DebugLevel)
	lc := fxtest.NewLifecycle(t)
	sd := mocks.NewMockShutdowner(ctrl)
	return &fixture{lc: lc, sd: sd, logs: logs, ctrl: ctrl, r: consumer.NewRunner(lc, sd, zap.New(core))}
}

// consumerThat returns a mock consumer named name whose Run does run.
func (f *fixture) consumerThat(name string, run func(ctx context.Context) error) *mocks.MockConsumer {
	c := mocks.NewMockConsumer(f.ctrl)
	c.EXPECT().Name().Return(name).AnyTimes()
	c.EXPECT().Run(gomock.Any()).DoAndReturn(run)
	return c
}

// Constitution VII: start runs every consumer in its own goroutine.
func TestRunnerStartsEachConsumer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		started := make(chan string, 2)
		for _, name := range []string{"a", "b"} {
			f.r.Add(f.consumerThat(name, func(ctx context.Context) error {
				started <- name
				<-ctx.Done()
				return ctx.Err()
			}))
		}

		f.lc.RequireStart()
		synctest.Wait()
		if len(started) != 2 {
			t.Fatalf("%d consumers running after start, want 2", len(started))
		}
		f.lc.RequireStop()
	})
}

// Constitution VII: stop cancels the context and returns only after Run has returned.
func TestRunnerStopWaitsForRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		returned := false
		f.r.Add(f.consumerThat("slow", func(ctx context.Context) error {
			<-ctx.Done()
			time.Sleep(time.Second) // cleanup after cancellation
			returned = true
			return ctx.Err()
		}))

		f.lc.RequireStart()
		f.lc.RequireStop()
		if !returned {
			t.Fatal("stop returned before Run did")
		}
		if n := f.logs.FilterLevelExact(zapcore.ErrorLevel).Len(); n != 0 {
			t.Errorf("%d error logs for a normal stop, want 0", n)
		}
	})
}

// Research R12: a consumer that fails on its own stops the app, with its name in the log.
func TestRunnerShutsDownOnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.sd.EXPECT().Shutdown(gomock.Any()).Return(nil)
		f.r.Add(f.consumerThat("upstream", func(context.Context) error {
			return errors.New("boom")
		}))

		f.lc.RequireStart()
		synctest.Wait()
		wantErrorLog(t, f.logs, "upstream")
		f.lc.RequireStop()
	})
}

// Research R12: a panic is recovered, logged and stops the app instead of crashing it.
func TestRunnerShutsDownOnPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.sd.EXPECT().Shutdown(gomock.Any()).Return(nil)
		f.r.Add(f.consumerThat("backfill", func(context.Context) error {
			panic("bad state")
		}))

		f.lc.RequireStart()
		synctest.Wait()
		wantErrorLog(t, f.logs, "backfill")
		f.lc.RequireStop()
	})
}

func wantErrorLog(t *testing.T, logs *observer.ObservedLogs, name string) {
	t.Helper()
	errs := logs.FilterLevelExact(zapcore.ErrorLevel).FilterField(zap.String("consumer", name))
	if errs.Len() != 1 {
		t.Fatalf("%d error logs for consumer %q, want 1; all logs: %v", errs.Len(), name, logs.All())
	}
}
