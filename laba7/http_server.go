package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

func loggingMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next(w, r)
		log.Printf("[%s] %s | Выполнено за: %v", r.Method, r.URL.Path, time.Since(start))
	}
}

func helloHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fmt.Fprintln(w, "Это базовый HTTP-сервер.")
}

func dataHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var jsonData map[string]interface{}
	if err := json.Unmarshal(body, &jsonData); err != nil {
		http.Error(w, "Неверный формат JSON", http.StatusBadRequest)
		return
	}

	fmt.Println("Полученные JSON данные:", jsonData)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "Данные успешно получены")
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/hello", loggingMiddleware(helloHandler))
	mux.HandleFunc("/data", loggingMiddleware(dataHandler))

	fmt.Println("HTTP-сервер запущен на порту 8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("Ошибка сервера: %v", err)
	}
}
