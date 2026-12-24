package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	name := os.Getenv("BACKEND_NAME")
	if name == "" {
		log.Fatal("BACKEND_NAME is required")
	}
	color := "#283d77"
	if name == "frontend-b" {
		color = "#733857"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", name)
		switch {
		case name == "api" && r.URL.Path == "/api/echo" && r.Method == http.MethodPost:
			echo(w, r)
		case name == "api" && r.URL.Path == "/api/inspect":
			inspect(w, r)
		case name == "api" && r.URL.Path == "/api/stream":
			stream(w)
		case name == "api" && r.URL.Path == "/api/echo":
			w.Header().Set("Allow", "POST")
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
		case name == "api":
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, "<!doctype html><html lang=\"en\"><title>%s</title><body style=\"background:%s;color:white\"><h1>%s</h1></body></html>\n", html.EscapeString(name), color, html.EscapeString(name))
		}
	})

	server := &http.Server{
		Addr: ":3000", Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func echo(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		http.Error(w, "could not read request body", http.StatusBadRequest)
		return
	}
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusCreated)
	w.Write(data)
}

func inspect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connection", "X-Test, close")
	w.Header().Set("X-Test", "response")
	json.NewEncoder(w).Encode(map[string]any{
		"method": r.Method, "target": r.RequestURI, "host": r.Host,
		"forwarded_for": r.Header.Get("X-Forwarded-For"),
		"request_id":    r.Header.Get("X-Request-ID"), "x_test": r.Header.Get("X-Test"),
		"connection": r.Header.Get("Connection"),
	})
}

func stream(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	controller := http.NewResponseController(w)
	for _, text := range []string{"first\n", "second\n", "third\n"} {
		if _, err := io.Copy(w, strings.NewReader(text)); err != nil {
			return
		}
		if err := controller.Flush(); err != nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
