package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	desktopInit()
	if err := run(); err != nil {
		fatalError(err)
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) == 2 && os.Args[1] == "--scrape-public" {
		if serveScrapes(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return nil
	}
	if len(os.Args) == 2 && os.Args[1] == "--read-public-topic" {
		if err := serveTopic(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return nil
	}
	path := flag.String("config", "", "path to local JSON configuration")
	noOpen := flag.Bool("no-open", false, "serve the app without opening the browser")
	setCache := flag.Bool("configure-cache", false, "apply cacheGiB to the configured TorrServer, then exit")
	flag.Parse()
	c, err := configuration(*path)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *setCache {
		if c.portable != nil {
			return errors.New("Portable cache settings are applied when TAKT starts")
		}
		if err = (Engine{c.TorrServer}).configureCache(ctx, c.CacheGiB); err != nil {
			return err
		}
		fmt.Printf("TorrServer cache target %d GiB\n", c.CacheGiB)
		return nil
	}
	lock, err := os.OpenFile(filepath.Join(c.Runtime, "app.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	address := "http://" + c.Listen
	if err = lockApp(lock); err != nil {
		if !*noOpen {
			openWindow(address)
			return nil
		}
		if c.portable != nil {
			return nil
		}
		return errors.New("TAKT already running")
	}
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	cleanup, err := launchServices(ctx, &c)
	if err != nil {
		return err
	}
	defer cleanup()
	db, err := database(filepath.Join(c.Data, "takt.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	app := newApp(ctx, c, db)
	srv := http.Server{Handler: app.routes(), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 45 * time.Second, IdleTimeout: 70 * time.Second, MaxHeaderBytes: 32768,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	fmt.Printf("[TAKT]  %s\n", address)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
			stop()
		}
	}()
	if !*noOpen {
		openWindow(address)
	}
	desktopLoop(ctx, stop, address, app)
	stop()
	app.shutdown()
	end, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return srv.Shutdown(end)
}
