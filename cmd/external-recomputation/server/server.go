package main

import (
	"cache-stampede-mitigation/internal/cache"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	pid := os.Getpid()
	log.SetPrefix("[" + strconv.Itoa(pid) + "][server] ")
	// Connect Redis.
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "", // no password set
		DB:       0,  // use default DB
	})
	defer rdb.Close()

	http.Handle("/", http.HandlerFunc(renderHtml(rdb)))
	addr := ":80"
	if port, ok := os.LookupEnv("APP_PORT"); ok {
		addr = ":" + port
	}

	log.Println("Listening on " + addr)
	err := http.ListenAndServe(addr, nil)
	if err != nil {
		log.Fatal(err)
	}
}

func renderHtml(rdb *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		val, err := rdb.Get(ctx, cache.HomepageKey).Result()
		// Cache miss
		if errors.Is(err, redis.Nil) {
			cancel()
			log.Println(err)
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, http.StatusText(http.StatusNotFound))
			return
		} else if err != nil {
			cancel()
			log.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
			return
		}
		cancel()

		fmt.Fprint(w, val)
	}
}
