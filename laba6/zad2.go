package main

import (
	"fmt"
	"sync"
	"time"
)

func generateFibonacci(n int, ch chan<- int) {
	a, b := 0, 1
	for i := 0; i < n; i++ {
		ch <- a
		a, b = b, a+b
		time.Sleep(100 * time.Millisecond)
	}
	close(ch)
}

func printFibonacci(ch <-chan int, wg *sync.WaitGroup) {
	defer wg.Done()
	for num := range ch {
		fmt.Printf("Получено число Фибоначчи: %d\n", num)
	}
}

func main() {
	fibChan := make(chan int)
	var wg sync.WaitGroup

	wg.Add(1)
	go generateFibonacci(10, fibChan)
	go printFibonacci(fibChan, &wg)

	wg.Wait()
}
