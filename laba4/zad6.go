package main

import "fmt"

func main() {
	var numbers []int
	var val int
	for {
		_, err := fmt.Scan(&val)
		if err != nil {
			break
		}
		numbers = append(numbers, val)
	}
	for i := len(numbers) - 1; i >= 0; i-- {
		fmt.Print(numbers[i])
		fmt.Print(" ")
	}
}
