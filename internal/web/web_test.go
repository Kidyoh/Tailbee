package web

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestServeBrotli(t *testing.T) {
	fsys := fstest.MapFS{
		"assets/app.js":    {Data: []byte("console.log(1)")},
		"assets/app.js.br": {Data: []byte("BR")},
	}
	req := httptest.NewRequest("GET", "/assets/app.js", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	rec := httptest.NewRecorder()
	if !serveBrotli(rec, req, fsys, "assets/app.js") {
		t.Fatal("expected brotli response")
	}
	if rec.Header().Get("Content-Encoding") != "br" || rec.Body.String() != "BR" || rec.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("headers=%v body=%q", rec.Header(), rec.Body.String())
	}
	req.Header.Set("Accept-Encoding", "gzip")
	if serveBrotli(httptest.NewRecorder(), req, fsys, "assets/app.js") {
		t.Fatal("must not serve br without Accept-Encoding: br")
	}
}
