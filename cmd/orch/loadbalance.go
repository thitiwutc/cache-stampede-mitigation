package main

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
)

type LoadBalancer struct {
	counter  uint64
	rproxies []*httputil.ReverseProxy
}

func NewLoadBalancer(urls []*url.URL) *LoadBalancer {
	rproxies := make([]*httputil.ReverseProxy, len(urls))
	for i, u := range urls {
		rproxies[i] = httputil.NewSingleHostReverseProxy(u)
	}

	return &LoadBalancer{
		counter:  0,
		rproxies: rproxies,
	}
}

func (lb *LoadBalancer) nextHost() *httputil.ReverseProxy {
	i := atomic.AddUint64(&lb.counter, 1)
	return lb.rproxies[(i-1)%uint64(len(lb.rproxies))]
}

func (lb *LoadBalancer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	lb.nextHost().ServeHTTP(w, r)
}
