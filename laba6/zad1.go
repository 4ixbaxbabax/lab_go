package main

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
)

func calcFactorial(n int, wg *sync.WaitGroup) {
	defer wg.Done()
	fact := 1
	for i := 1; i <= n; i++ {
		fact *= i
		fmt.Printf("Факториал шаг %d: %d\n", i, fact)
		time.Sleep(150 * time.Millisecond)
	}
	fmt.Printf("Факториал итог %d! = %d\n", n, fact)
}

func generateRandoms(count int, wg *sync.WaitGroup) {
	defer wg.Done()
	for i := 1; i <= count; i++ {
		num := rand.Intn(100)
		fmt.Printf("Рандом число №%d: %d\n", i, num)
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Println("Рандом генерация завершена")
}

func sumSeries(limit int, wg *sync.WaitGroup) {
	defer wg.Done()
	sum := 0
	for i := 1; i <= limit; i++ {
		sum += i
		fmt.Printf("Добавлено %d, Сумма ряда: %d\n", i, sum)
		time.Sleep(120 * time.Millisecond)
	}
	fmt.Printf("Сумма ряда итог %d = %d\n", limit, sum)
}

func main() {
	var wg sync.WaitGroup
	wg.Add(3)

	go calcFactorial(5, &wg)
	go generateRandoms(4, &wg)
	go sumSeries(6, &wg)

	wg.Wait()
}
