# cache-stampede-mitigation

A hands-on learning of [cache-stampede-mitigation](https://en.wikipedia.org/wiki/Cache_stampede)

## Run load tests

```sh
./test-load.sh <approach>
```

`approch` is one of

- `no-mitigation` No cache stampede mitigation. Used as a baseline.
- `locking` Locking
- `er` External recomputation
- `pee` Probabilistic early expiration
