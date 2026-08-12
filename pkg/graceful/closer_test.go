package graceful_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/owakira/shiori/pkg/graceful"
)

type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) hook(name string, err error) graceful.CloseFunc {
	return func(context.Context) error {
		r.mu.Lock()
		defer r.mu.Unlock()

		r.calls = append(r.calls, name)

		return err
	}
}

func (r *recorder) recorded() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.calls...)
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func TestNewCloserIsUsableWithoutFuncs(t *testing.T) {
	c := graceful.NewCloser()
	if c == nil {
		t.Fatal("NewCloser() = nil, want a closer")
	}

	if err := c.Close(context.Background()); err != nil {
		t.Errorf("Close() = %v, want nil", err)
	}
}

func TestCloseRunsEveryFuncInRegistrationOrder(t *testing.T) {
	var (
		rec = &recorder{}
		c   = graceful.NewCloser()
	)

	c.Add(rec.hook("first", nil))
	c.Add(rec.hook("second", nil))
	c.Add(rec.hook("third", nil))

	if err := c.Close(context.Background()); err != nil {
		t.Fatalf("Close() = %v, want nil", err)
	}

	want := []string{"first", "second", "third"}
	if got := rec.recorded(); !equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestClosePassesContextToFuncs(t *testing.T) {
	type key struct{}

	var (
		ctx  = context.WithValue(context.Background(), key{}, "value")
		got  any
		c    = graceful.NewCloser()
		done = make(chan struct{})
	)

	c.Add(func(ctx context.Context) error {
		got = ctx.Value(key{})
		close(done)

		return nil
	})

	if err := c.Close(ctx); err != nil {
		t.Fatalf("Close() = %v, want nil", err)
	}

	<-done

	if got != "value" {
		t.Errorf("ctx.Value = %v, want %q", got, "value")
	}
}

func TestCloseReturnsJoinedErrorsAndKeepsGoing(t *testing.T) {
	var (
		errFirst = errors.New("first failed")
		errThird = errors.New("third failed")
		rec      = &recorder{}
		c        = graceful.NewCloser()
	)

	c.Add(rec.hook("first", errFirst))
	c.Add(rec.hook("second", nil))
	c.Add(rec.hook("third", errThird))

	err := c.Close(context.Background())
	if err == nil {
		t.Fatal("Close() = nil, want error")
	}

	for _, want := range []error{errFirst, errThird} {
		if !errors.Is(err, want) {
			t.Errorf("Close() = %v, want it to wrap %v", err, want)
		}
	}

	want := []string{"first", "second", "third"}
	if got := rec.recorded(); !equal(got, want) {
		t.Errorf("calls = %v, want %v: a failing func must not stop the rest", got, want)
	}
}

func TestCloseReturnsContextErrorWhenDeadlineExpires(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	c := graceful.NewCloser()
	c.Add(func(context.Context) error {
		<-release

		return nil
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := c.Close(ctx)
	if err == nil {
		t.Fatal("Close() = nil, want error")
	}

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Close() = %v, want it to wrap context.DeadlineExceeded", err)
	}
}

func TestCloseReturnsContextErrorWhenCancelled(t *testing.T) {
	var (
		release = make(chan struct{})
		started = make(chan struct{})
	)
	defer close(release)

	c := graceful.NewCloser()
	c.Add(func(context.Context) error {
		close(started)
		<-release

		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		<-started
		cancel()
	}()

	err := c.Close(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Close() = %v, want it to wrap context.Canceled", err)
	}
}

func TestCloseIgnoresFuncErrorsWhenContextEndsFirst(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	c := graceful.NewCloser()
	c.Add(func(context.Context) error {
		<-release

		return errors.New("too late")
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := c.Close(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close() = %v, want it to wrap context.DeadlineExceeded", err)
	}
}

func TestAddIsSafeForConcurrentUse(t *testing.T) {
	const hooks = 64

	var (
		c  = graceful.NewCloser()
		wg sync.WaitGroup
	)

	wg.Add(hooks)

	for range hooks {
		go func() {
			defer wg.Done()

			c.Add(func(context.Context) error { return nil })
		}()
	}

	wg.Wait()

	rec := &recorder{}
	for range hooks {
		c.Add(rec.hook("counted", nil))
	}

	if err := c.Close(context.Background()); err != nil {
		t.Fatalf("Close() = %v, want nil", err)
	}

	if got := len(rec.recorded()); got != hooks {
		t.Errorf("ran %d recorded hooks, want %d", got, hooks)
	}
}
