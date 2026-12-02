package main

import (
	"fmt"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type ChatServer struct {
	clients map[*websocket.Conn]bool
	mu      sync.Mutex
}

func NewChatServer() *ChatServer {
	return &ChatServer{
		clients: make(map[*websocket.Conn]bool),
	}
}

func (s *ChatServer) handleConnections(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer ws.Close()

	s.mu.Lock()
	s.clients[ws] = true
	s.mu.Unlock()

	fmt.Println("Новый клиент подключен к чату!")

	for {
		_, msg, err := ws.ReadMessage()
		if err != nil {
			s.mu.Lock()
			delete(s.clients, ws)
			s.mu.Unlock()
			fmt.Println("Клиент отключился")
			break
		}

		s.broadcast(msg)
	}
}

func (s *ChatServer) broadcast(msg []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for client := range s.clients {
		err := client.WriteMessage(websocket.TextMessage, msg)
		if err != nil {
			log.Printf("Ошибка отправки клиенту: %v", err)
			client.Close()
			delete(s.clients, client)
		}
	}
}

func main() {
	server := NewChatServer()

	http.HandleFunc("/ws", server.handleConnections)

	fmt.Println("WebSocket чат-сервер запущен на порту 8082 (ws://localhost:8082/ws)")
	if err := http.ListenAndServe(":8082", nil); err != nil {
		log.Fatalf("Ошибка запуска WebSocket сервера: %v", err)
	}
}
