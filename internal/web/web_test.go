package web

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type source struct{ cancelled chan struct{} }

func (s source) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 1)
	ch <- []byte(`{"percent":42}`)
	return ch, func() { close(s.cancelled) }
}

func TestServeur(t *testing.T) {
	src := source{make(chan struct{})}
	srv := httptest.NewServer(Handler(src, http.NotFoundHandler()))
	defer srv.Close()
	for path, want := range map[string]int{"/": 200, "/app.js": 200, "/video-rtc.js": 200, "/healthz": 200,
		"/.env": 404, "/api/streams": 404, "/api/video/x": 404} {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != want {
			t.Errorf("%s : %d au lieu de %d", path, r.StatusCode, want)
		}
	}
	r, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() && !strings.HasPrefix(sc.Text(), "data:") {
	}
	if sc.Text() != `data: {"percent":42}` {
		t.Errorf("télémétrie : %q", sc.Text())
	}
	r.Body.Close()
	<-src.cancelled // l'abonnement est libéré au départ du navigateur
}
