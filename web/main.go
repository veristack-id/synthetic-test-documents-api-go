// Browser demo server: serves web/public and proxies /api/* to Veristack, adding the
// X-API-Key header here so the key never reaches the browser.
//
// Usage: go run ./web
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/veristack-id/synthetic-test-documents-api-go/internal/exutil"
)

// Veristack paths the proxy forwards. Anything else gets a 404.
var allowed = []*regexp.Regexp{
	regexp.MustCompile(`^/synthetic/templates$`),
	regexp.MustCompile(`^/synthetic/templates/facets$`),
	regexp.MustCompile(`^/synthetic/templates/[\w-]+$`),
	regexp.MustCompile(`^/synthetic/generate$`),
	regexp.MustCompile(`^/synthetic/generate/[\w-]+(/finalize)?$`),
	regexp.MustCompile(`^/synthetic/balance$`),
	regexp.MustCompile(`^/synthetic/saved(/\d+(/image)?)?$`),
}

func main() {
	vs := exutil.Client()
	root := exutil.Root()

	// Windows can map these to other types; module scripts need a JavaScript one.
	_ = mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".css", "text/css; charset=utf-8")
	_ = mime.AddExtensionType(".html", "text/html; charset=utf-8")

	port := os.Getenv("PORT")
	if port == "" {
		port = "3055"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path[len("/api"):]
		ok := false
		for _, re := range allowed {
			ok = ok || re.MatchString(path)
		}
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"not_proxied","message":"This path is not exposed by the demo."}`)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		target := vs.BaseURL + path
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		req.Header.Set("X-API-Key", vs.APIKey)
		if ct := r.Header.Get("Content-Type"); ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		started := time.Now()
		up, err := vs.HTTP.Do(req)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprintf(w, `{"error":"proxy_error","message":%q}`, err.Error())
			return
		}
		defer up.Body.Close()
		log.Printf("%s %s -> %d (%d ms)", r.Method, path, up.StatusCode, time.Since(started).Milliseconds())
		ct := up.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/json"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(up.StatusCode)
		_, _ = io.Copy(w, up.Body)
	})
	mux.Handle("/samples/", http.StripPrefix("/samples/", http.FileServer(http.Dir(exutil.SamplesDir()))))
	mux.Handle("/lib/", http.StripPrefix("/lib/", http.FileServer(http.Dir(filepath.Join(root, "web", "lib")))))
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(root, "web", "public"))))

	log.Printf("Veristack synthetic document demo (Go) on http://localhost:%s  (API: %s)", port, vs.BaseURL)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, mux))
}
