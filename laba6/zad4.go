package main

import (
	"fmt"
	"sync"
)

func runCounter(useMutex bool) int {
	counter := 0
	var wg sync.WaitGroup
	var mu sync.Mutex

	goroutinesCount := 10000
	incrementsPerGoroutine := 100000

	wg.Add(goroutinesCount)

	for i := 0; i < goroutinesCount; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < incrementsPerGoroutine; j++ {
				if useMutex {
					mu.Lock()
					counter++
					mu.Unlock()
				} else {
					counter++
				}
			}
		}()
	}

	wg.Wait()
	return counter
}

func main() {
	expected := 10000 * 100000

	resWithoutMutex := runCounter(false)
	fmt.Printf("Без мьютекса: Ожидалось = %d, Получено = %d (Потеряно: %d)\n",
		expected, resWithoutMutex, expected-resWithoutMutex)

	resWithMutex := runCounter(true)
	fmt.Printf("С мьютексом:   Ожидалось = %d, Получено = %d (Потеряно: %d)\n",
		expected, resWithMutex, expected-resWithMutex)
}
