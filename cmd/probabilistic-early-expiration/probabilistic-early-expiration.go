package main

import (
	"bytes"
	"cache-stampede-mitigation/internal/cache"
	"cache-stampede-mitigation/internal/custom"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	pid := os.Getpid()
	log.SetPrefix("[" + strconv.Itoa(pid) + "][probabilistic-early-expiration] ")
	// Connect Redis.
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "", // no password set
		DB:       0,  // use default DB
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

type CacheValue struct {
	Data string `json:"data"`
	// Delta is the time to recompute data.
	Delta time.Duration `json:"delta"`
}

// Negative values from Redis EXPIRETIME command.
const (
	noExpiry    time.Duration = -1
	keyNotExist time.Duration = -2
)

func renderHtml(pid int, rdb *redis.Client, optBeta ...float64) http.HandlerFunc {
	// beta controls how early the expiration is.
	beta := 1.2
	if len(optBeta) > 0 {
		beta = optBeta[0]
	}

	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		expiredAt, err := rdb.ExpireTime(ctx, cache.HomepageKey).Result()
		if err != nil {
			cancel()
			log.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
			return
		}
		cancel()

		ctx, cancel = context.WithTimeout(context.Background(), 1*time.Second)
		cacheValStr, err := rdb.Get(ctx, cache.HomepageKey).Result()
		// Set new cache value when cache miss.
		if errors.Is(err, redis.Nil) {
			cancel()

			log.Println("Cache missed. Writing data to cache.")
			start := time.Now()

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

			now := time.Now()

			buf := new(bytes.Buffer)
			data := struct {
				Pid          int
				RenderedAt   time.Time
				RandomNumber int
			}{
				Pid:          pid,
				RenderedAt:   now,
				RandomNumber: rand.Intn(100),
			}

			// Render home page to buffer.
			err = tmpl.Execute(buf, data)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			cacheVal := CacheValue{
				Data:  buf.String(),
				Delta: time.Since(start),
			}

			cacheValBytes, err := json.Marshal(cacheVal)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			// Cache data
			ctx, cancel = context.WithTimeout(context.Background(), 1*time.Second)
			err = rdb.Set(ctx, cache.HomepageKey, cacheValBytes, cache.HomepageKeyTtl).Err()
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

		var cacheVal CacheValue
		err = json.Unmarshal([]byte(cacheValStr), &cacheVal)
		if err != nil {
			log.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
			return
		}

		randDur := time.Duration(-1 *
			float64(cacheVal.Delta) *
			beta *
			math.Log(rand.Float64()))
		randNow := time.Now().Add(randDur)
		if randNow.Unix() > int64(expiredAt.Seconds()) {
			log.Printf("Expires cache early. randNow=%s expiry=%s\n",
				randNow.Format("15:04:05"),
				time.Unix(int64(expiredAt.Seconds()), 0).Format("15:04:05"))

			start := time.Now()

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

			now := time.Now()

			buf := new(bytes.Buffer)
			data := struct {
				Pid          int
				RenderedAt   time.Time
				RandomNumber int
			}{
				Pid:          pid,
				RenderedAt:   now,
				RandomNumber: rand.Intn(100),
			}

			// Render home page to buffer.
			err = tmpl.Execute(buf, data)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			cacheVal = CacheValue{
				Data:  buf.String(),
				Delta: time.Since(start),
			}

			cacheValBytes, err := json.Marshal(cacheVal)
			if err != nil {
				log.Println(err)
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, http.StatusText(http.StatusInternalServerError))
				return
			}

			// Cache data
			ctx, cancel = context.WithTimeout(context.Background(), 1*time.Second)
			err = rdb.Set(ctx, cache.HomepageKey, cacheValBytes, cache.HomepageKeyTtl).Err()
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
		}

		fmt.Fprint(w, cacheVal.Data)
	}
}
