package main

import "fmt"

func main() {
	var a, b float32
	fmt.Scan(&a)
	fmt.Scan(&b)
	var summa = a + b
	var raz = a - b

	fmt.Println(summa)
	fmt.Println(raz)

}
