package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// FE-04: panel alert real-time. Browser membuka koneksi Server-Sent Events ke /api/stream
// dan menerima event "alert" begitu alert baru dibuat, tanpa menunggu polling.

type hub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

var alertHub = &hub{subs: map[chan []byte]struct{}{}}

func (h *hub) publish(event string, v any) {
	b, _ := json.Marshal(v)
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b))
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default: // klien lambat: lewati, klien tetap punya polling cadangan
		}
	}
}

func (api *API) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "Streaming tidak didukung.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan []byte, 16)
	alertHub.mu.Lock()
	alertHub.subs[ch] = struct{}{}
	alertHub.mu.Unlock()
	defer func() {
		alertHub.mu.Lock()
		delete(alertHub.subs, ch)
		alertHub.mu.Unlock()
	}()

	fmt.Fprint(w, "retry: 3000\nevent: ready\ndata: {}\n\n")
	fl.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = w.Write(msg)
			fl.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}
