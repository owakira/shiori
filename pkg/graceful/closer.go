package graceful

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type CloseFunc func(ctx context.Context) error

type Closer struct {
	mu    sync.Mutex
	funcs []CloseFunc
}

func NewCloser() *Closer {
	return &Closer{}
}

func (c *Closer) Add(f CloseFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.funcs = append(c.funcs, f)
}

func (c *Closer) Close(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	var (
		errs     = make([]error, 0, len(c.funcs))
		complete = make(chan struct{})
	)

	go func() {
		for _, fn := range c.funcs {
			if err := fn(ctx); err != nil {
				errs = append(errs, err)
			}
		}

		close(complete)
	}()

	select {
	case <-complete:
	case <-ctx.Done():
		return fmt.Errorf("shutdown cancelled: %w", ctx.Err())
	}
	
	return errors.Join(errs...)
}
