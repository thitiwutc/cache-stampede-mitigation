// Worker updates cache instead of the servers.
package main

import (
	"bytes"
	"cache-stampede-mitigation/internal/cache"
	"cache-stampede-mitigation/internal/custom"
	"context"
	"crypto/rand"
	"fmt"
	"html/template"
	"log"
	"math/big"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	pid := os.Getpid()
	log.SetPrefix("[" + strconv.Itoa(pid) + "][worker] ")
	// Connect Redis.
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "", // no password set
		DB:       0,  // use default DB
	})
	defer rdb.Close()

	f, err := custom.ReadFile("./home.html.gotmpl")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	tmpl, err := template.New("homepage-tmpl").Parse(string(f))
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	rnum, err := rand.Int(rand.Reader, big.NewInt(100))
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	buf := new(bytes.Buffer)
	now := time.Now()
	data := struct {
		Pid          int
		RenderedAt   time.Time
		RandomNumber int
	}{
		Pid:          pid,
		RenderedAt:   now,
		RandomNumber: int(rnum.Int64()),
	}

	// Render home page to buffer.
	err = tmpl.Execute(buf, data)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	// Cache data
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	err = rdb.Set(ctx, cache.HomepageKey, buf.String(), cache.HomepageKeyTtl).Err()
	if err != nil {
		cancel()
		fmt.Println(err)
		os.Exit(2)
	}
	cancel()
	log.Println("Wrote data to cache")

	// Set cache value near expiration time.
	beforeExpire := cache.HomepageKeyTtl * 80 / 100
	timer := time.NewTimer(beforeExpire)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	for {
		select {
		case <-sig:
			log.Println("Terminating program")
			return
		case <-timer.C:
			b, err := custom.ReadFile("./home.html.gotmpl")
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}

			tmpl, err := template.New("homepage-tmpl").Parse(string(b))
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}

			rnum, err := rand.Int(rand.Reader, big.NewInt(100))
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}

			now := time.Now()
			data := struct {
				Pid          int
				RenderedAt   time.Time
				RandomNumber int
			}{
				Pid:          pid,
				RenderedAt:   now,
				RandomNumber: int(rnum.Int64()),
			}

			// Render home page to buffer.
			buf.Reset()
			err = tmpl.Execute(buf, data)
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}

			// Cache data
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			err = rdb.Set(ctx, cache.HomepageKey, buf.String(), cache.HomepageKeyTtl).Err()
			if err != nil {
				cancel()
				fmt.Println(err)
				os.Exit(2)
			}
			cancel()
			log.Println("Wrote data to cache")

			timer.Reset(beforeExpire)
		}
	}
}
