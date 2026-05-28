package main

import (
	"bytes"
	"cache-stampede-mitigation/internal/cache"
	"cache-stampede-mitigation/internal/custom"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	pid := os.Getpid()
	log.SetPrefix("[" + strconv.Itoa(pid) + "][no-mitigation] ")
	// Connect Redis.
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "", // no password set
		DB:       0,  // use default DB
		OnConnect: func(ctx context.Context, cn *redis.Conn) error {
			log.Println("Connected to Redis")
			return nil
		},
	})
	defer rdb.Close()

	http.Handle("/", http.HandlerFunc(renderHtml(pid, rdb)))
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

func renderHtml(pid int, rdb *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		val, err := rdb.Get(ctx, cache.HomepageKey).Result()
		// Cache miss
		if errors.Is(err, redis.Nil) {
			cancel()

			log.Println("Cache missed. Writing data to cache.")

			b, err := custom.ReadFile("./home.html.gotmpl")
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			tmpl, err := template.New("homepage-tmpl").Parse(string(b))
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			rnum, err := rand.Int(rand.Reader, big.NewInt(100))
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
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
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			// Cache data
			ctx, cancel = context.WithTimeout(context.Background(), 1*time.Second)
			err = rdb.Set(ctx, cache.HomepageKey, buf.String(), cache.HomepageKeyTtl).Err()
			if err != nil {
				cancel()
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}
			cancel()
			log.Println("Wrote data to cache")

			_, err = buf.WriteTo(w)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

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
