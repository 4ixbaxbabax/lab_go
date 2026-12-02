package main

import "fmt"

func main() {
	var a, b, summ int
	fmt.Println("Сколько чисел?")
	fmt.Scan(&a)
	for i := 0; i <= a; i++ {
		fmt.Scan(&b)
		summ += b
	}
	fmt.Println(summ)
}
