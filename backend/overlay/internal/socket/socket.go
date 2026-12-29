package socket

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"time"
)

func Serve(ctx context.Context, s *http.Server) error {
	if os.Getenv("BROKA_ENGINE_FD") != "3" {
		return errors.New("inherited socket required")
	}
	f := os.NewFile(3, "http")
	if f == nil {
		return errors.New("missing socket")
	}
	l, e := net.FileListener(f)
	f.Close()
	if e != nil {
		return e
	}
	defer l.Close()
	if l.Addr().Network() != "unix" {
		return errors.New("invalid socket")
	}
	h := s.Handler
	s.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = r.Header.Get("X-Broka-Peer")
		r.Header.Del("X-Broka-Peer")
		h.ServeHTTP(w, r)
	})
	parent := os.Getppid()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
			case <-t.C:
				if os.Getppid() == parent {
					continue
				}
			}
			deadline, done := context.WithTimeout(context.Background(), 15*time.Second)
			defer done()
			_ = s.Shutdown(deadline)
			return
		}
	}()
	err := s.Serve(l)
	if errors.Is(err, http.ErrServerClosed) {
		<-drained
		return nil
	}
	return err
}
