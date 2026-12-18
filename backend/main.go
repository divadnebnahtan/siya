package main

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

func handler(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Error reading request body", http.StatusBadRequest)
		return
	}

	fmt.Println(string(body))

	w.WriteHeader(http.StatusOK)
}

func main() {
	server := &http.Server{
		Addr:        ":5055",
		Handler:     http.HandlerFunc(handler),
		ReadTimeout: 10 * time.Second,
	}

	fmt.Println("SERVER STARTED :5055")

	server.ListenAndServe()
}
