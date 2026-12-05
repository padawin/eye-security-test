package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

func CreateHTTPServer(portObserver func(int), mux http.Handler) func() {
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", 0),
		Handler: mux,
	}

	shutdownErrorChan := make(chan error)
	shutDownChan := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)

	go func() {
		defer cancel()
		<-shutDownChan
		shutdownErrorChan <- srv.Shutdown(ctx)
		close(shutdownErrorChan)
	}()

	go func() {
		err := ListenAndServe(srv, portObserver)
		if !errors.Is(err, http.ErrServerClosed) {
			fmt.Println(err.Error())
		}

		err = <-shutdownErrorChan
		if err != nil {
			fmt.Println(err.Error())
		}
	}()
	return func() {
		shutDownChan <- struct{}{}
		close(shutDownChan)
	}
}

// ListenAndServe listens on the TCP network address srv.Addr and then
// calls [Serve] to handle requests on incoming connections.
// Accepted connections are configured to enable TCP keep-alives.
//
// If srv.Addr is blank, ":http" is used.
//
// ListenAndServe always returns a non-nil error. After [Server.Shutdown] or [Server.Close],
// the returned error is [ErrServerClosed].
//
// Taken and adjusted from go/src/net/http/server.go
func ListenAndServe(srv *http.Server, portObserver func(int)) error {
	addr := srv.Addr
	if addr == "" {
		addr = ":http"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	portObserver(ln.Addr().(*net.TCPAddr).Port)
	return srv.Serve(ln)
}
