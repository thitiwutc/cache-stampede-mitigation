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

## Load test result

*Condition*

- 20 Vus
- Duration: 2m (2 minutes)
- 10 server replicas

### No mitigation

This is used as a baseline.

![no-migitation-load-test-result](./no-migitation-load-test-result.png)

### Locking

![locking-load-test-result.png](./locking-load-test-result.png)

### External recomputation

![external-recomputation-load-test-result](./external-recomputation-load-test-result.png)

### Probabilistic early expiration

![early-expiration-load-test-result](./early-expiration-load-test-result.png)
