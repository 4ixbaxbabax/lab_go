package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

func handleConnection(ctx context.Context, conn net.Conn, wg *sync.WaitGroup) {
	defer wg.Done()
	defer conn.Close()

	fmt.Println("Новое соединение:", conn.RemoteAddr())
	reader := bufio.NewReader(conn)

	message, err := reader.ReadString('\n')
	if err != nil {
		fmt.Println("Ошибка чтения:", err)
		return
	}
	fmt.Printf("Получено от %s: %s", conn.RemoteAddr(), message)

	_, err = conn.Write([]byte("Сообщение успешно получено\n"))
	if err != nil {
		fmt.Println("Ошибка отправки:", err)
	}
}

func main() {
	listener, err := net.Listen("tcp", ":8081")
	if err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
		return
	}
	defer listener.Close()

	fmt.Println("TCP-сервер слушает порт 8081")

	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		fmt.Println("\nОстановка сервера")
		cancel()
		listener.Close()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				fmt.Println("Сервер завершает работу, ожидание активных соединений")
				wg.Wait()
				fmt.Println("Все соединения закрыты.")
				return
			default:
				fmt.Println("Ошибка при принятии соединения:", err)
				continue
			}
		}

		wg.Add(1)
		go handleConnection(ctx, conn, &wg)
	}
}
