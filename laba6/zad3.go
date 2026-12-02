package main

import (
	"fmt"
	"math/rand"
	"time"
)

func main() {
	numChan := make(chan int)
	msgChan := make(chan string)
	parityWorkChan := make(chan int)

	go func() {
		for i := 0; i < 5; i++ {
			n := rand.Intn(100)
			numChan <- n
			parityWorkChan <- n
			time.Sleep(150 * time.Millisecond)
		}
	}()

	go func() {
		for i := 0; i < 5; i++ {
			n := <-parityWorkChan
			if n%2 == 0 {
				msgChan <- fmt.Sprintf("Число %d — четное", n)
			} else {
				msgChan <- fmt.Sprintf("Число %d — нечетное", n)
			}
		}
	}()

	for i := 0; i < 10; i++ {
		select {
		case num := <-numChan:
			fmt.Printf("Сгенерировано: %d\n", num)
		case msg := <-msgChan:
			fmt.Printf("Четность: %s\n", msg)
		case <-time.After(1 * time.Second):
			fmt.Println("Данных нет")
			return
		}
	}
}
