package balancer

import (
	"context"
	"fmt"
	"time"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"lb/bluegreen"
)

type Addresses struct {
	BlueBackendAddr    string
	BlueFrontendAddr   string
	GreenBackendAddr   string
	GreenFrontendAddr  string
}

type ServicePair struct {
	blueProxy *httputil.ReverseProxy
	greenProxy *httputil.ReverseProxy
	blueAddr string
	greenAddr string
}

type Balancer struct {
	mu       sync.RWMutex
	active   atomic.Uint32

	blueWg   sync.WaitGroup
	greenWg  sync.WaitGroup
	
	backend  *ServicePair
	frontend *ServicePair
}

func newServicePair(blueAddr, greenAddr string) (*ServicePair, error) {
	blueURL, err := url.Parse(blueAddr)
	if err != nil {
		return nil, fmt.Errorf("bad blue addr %q: %w", blueAddr, err)
	}
	greenURL, err := url.Parse(greenAddr)
	if err != nil {
		return nil, fmt.Errorf("bad green addr %q: %w", greenAddr, err)
	}

	return &ServicePair {
		blueProxy: newProxy(blueURL),
		greenProxy: newProxy(greenURL),
		blueAddr: blueAddr,
		greenAddr: greenAddr,
	}, nil
}

func newProxy(target *url.URL) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if err == context.Canceled {
			return
		}
		http.Error(w, "upstream error: "+err.Error(), http.StatusBadGateway)
	}
	
	proxy.Transport = &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     90 * time.Second,
	}
	
	return proxy
}

func New(
	blueBackendAddr,
	blueFrontendAddr,
	greenBackendAddr,
	greenFrontendAddr string,
) (*Balancer, error) {
	backend, err := newServicePair(blueBackendAddr, greenBackendAddr)
	if err != nil {
		return nil, err
	}
	frontend, err := newServicePair(blueFrontendAddr, greenFrontendAddr)
	if err != nil {
		return nil, err
	}
	
	return &Balancer{
		active: atomic.Uint32{},
		backend: backend,
		frontend: frontend,
	}, nil
}

func (b *Balancer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		r.Header.Set("X-Forwarded-For", realIP)
	}
	
	active := bluegreen.Color(b.active.Load())

	if strings.HasPrefix(r.URL.Path, "/api/") {
		b.serveBackend(w, r, active)
	} else {
		b.serveFrontend(w, r, active)
	}
}

func (b *Balancer) serveBackend(w http.ResponseWriter, r *http.Request, active bluegreen.Color) {
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)

	if active == bluegreen.Blue {
		b.backend.blueProxy.ServeHTTP(w, r)
	} else {
		b.backend.greenProxy.ServeHTTP(w, r)
	}
}

func (b *Balancer) serveFrontend(w http.ResponseWriter, r *http.Request, active bluegreen.Color) {
	if strings.HasPrefix(r.URL.Path, "/_next/image") {
        w.Header().Set("Access-Control-Allow-Origin", "http://localhost")
        w.Header().Set("Access-Control-Allow-Credentials", "true")
        w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
        w.Header().Set("Access-Control-Allow-Headers", "Accept,Authorization,Cache-Control,Content-Type,DNT,If-Modified-Since,Keep-Alive,Origin,User-Agent,X-Requested-With")

        if r.Method == http.MethodOptions {
            w.WriteHeader(http.StatusNoContent)
            return
        }
    }
    
    if !strings.HasPrefix(r.URL.Path, "/_next/static") {
        w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
    }
    
	if r.Header.Get("Upgrade") == "websocket" {
		r.Header.Set("Connection", "Upgrade")
	}

	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")

	if active == bluegreen.Blue {
		b.frontend.blueProxy.ServeHTTP(w, r)
	} else {
		b.frontend.greenProxy.ServeHTTP(w, r)
	}
}

func (b *Balancer) GetActive() bluegreen.Color {
	return bluegreen.Color(b.active.Load())
}

func (b *Balancer) GetAddresses() *Addresses {
	return &Addresses{
		BlueBackendAddr: b.backend.blueAddr,
		BlueFrontendAddr: b.frontend.blueAddr,
		GreenBackendAddr: b.backend.greenAddr,
		GreenFrontendAddr: b.frontend.greenAddr,
	}
} 

func (b *Balancer) Switch() (bluegreen.Color, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active.Swap(uint32(
		bluegreen.Color(b.active.Load()).Opposite(),
	))
	return bluegreen.Color(b.active.Load()), nil
}

func (b *Balancer) SwitchTo(color bluegreen.Color) error {
	if color != bluegreen.Blue && color != bluegreen.Green {
		return fmt.Errorf("unknown color: %s", color)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active.Swap(uint32(color))
	return nil
}

func (b *Balancer) Status() map[string]any {
	b.mu.RLock()
	defer b.mu.RUnlock()

	activeStr := "blue"
    inactiveStr := "green"
	if b.active.Load() == uint32(bluegreen.Green) {
		activeStr = "green"
        inactiveStr = "blue"
	}
	
	return map[string]any{
		"active": activeStr,
		"inactive": inactiveStr,
		"services": map[string]any{
			"backend": map[string]string{
				"blue": b.backend.blueAddr,
				"green": b.backend.greenAddr,
			},
			"frontend": map[string]string{
				"blue": b.frontend.blueAddr,
				"green": b.frontend.greenAddr,
			},
		},
	}
}

func (b *Balancer) Drained(color bluegreen.Color) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		if color == bluegreen.Blue {
			b.blueWg.Wait()
		} else {
			b.greenWg.Wait()
		}
		close(ch)
	}()
	return ch
}
