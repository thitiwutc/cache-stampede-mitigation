package main

import (
	"bytes"
	"cache-stampede-mitigation/internal/custom"
	"context"
	"crypto/rand"
	"encoding/json"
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
	log.SetPrefix("[" + strconv.Itoa(pid) + "][locking] ")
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

type HomepageCache struct {
	Data       string    `json:"data"`
	FreshUntil time.Time `json:"fresh_until"`
}

func renderHtml(pid int, rdb *redis.Client) http.HandlerFunc {
	homepageKey := "homepage"
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		val, err := rdb.Get(ctx, homepageKey).Result()
		// Cache miss
		if errors.Is(err, redis.Nil) {
			cancel()

			log.Println("Cache missed. Writing data to cache.")

			// Acquire lock
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			locked, err := rdb.SetNX(ctx, "homepage-render-lock", "1", 5*time.Second).Result()
			if err != nil {
				cancel()
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			// Wait for the value to be set with timeout.
			if !locked {
				time.Sleep(200 * time.Millisecond)
				ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
				val, err := rdb.Get(ctx, homepageKey).Result()
				if errors.Is(err, redis.Nil) {
					cancel()
					log.Println(err)
					w.WriteHeader(http.StatusServiceUnavailable)
					fmt.Fprint(w, http.StatusText(http.StatusServiceUnavailable))
					return
				} else if err != nil {
					cancel()
					log.Println(err)
					w.WriteHeader(http.StatusInternalServerError)
					fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
					return
				}
				cancel()

				var cacheData HomepageCache
				err = json.Unmarshal([]byte(val), &cacheData)
				if err != nil {
					log.Println(err)
					w.WriteHeader(http.StatusInternalServerError)
					fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
					return
				}

				fmt.Fprint(w, cacheData.Data)
				return
			}

			f, err := custom.ReadFile("./home.html.gotmpl")
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			tmpl, err := template.New("homepage-tmpl").Parse(string(f))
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

			cacheData := HomepageCache{
				Data:       buf.String(),
				FreshUntil: now.Add(5 * time.Second),
			}
			cacheDataJson, err := json.Marshal(cacheData)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			// Cache data
			ctx, cancel = context.WithTimeout(context.Background(), 1*time.Second)
			err = rdb.Set(ctx, homepageKey, cacheDataJson, 0).Err()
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

		var cacheData HomepageCache
		err = json.Unmarshal([]byte(val), &cacheData)
		if err != nil {
			log.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
			return
		}

		// Refresh stale data
		if time.Now().After(cacheData.FreshUntil) {
			log.Println("Data is stale")
			// Acquire lock
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			locked, err := rdb.SetNX(ctx, "homepage-render-lock", "1", 5*time.Second).Result()
			if err != nil {
				cancel()
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}
			cancel()

			if !locked {
				fmt.Fprint(w, cacheData.Data)
				return
			}

			log.Println("Refreshing data")
			f, err := custom.ReadFile("./home.html.gotmpl")
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			tmpl, err := template.New("homepage-tmpl").Parse(string(f))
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

			cacheData := HomepageCache{
				Data:       buf.String(),
				FreshUntil: now.Add(5 * time.Second),
			}
			cacheDataJson, err := json.Marshal(cacheData)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			// Cache data
			ctx, cancel = context.WithTimeout(context.Background(), 1*time.Second)
			err = rdb.Set(ctx, homepageKey, cacheDataJson, 0).Err()
			if err != nil {
				cancel()
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}
			cancel()
			log.Println("Refreshed data")

			_, err = buf.WriteTo(w)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			return
		}

		log.Println("Data is fresh")
		fmt.Fprint(w, cacheData.Data)
	}
}
