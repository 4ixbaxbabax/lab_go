package main

import "fmt"

func main() {
	var a, b, c int
	fmt.Scan(&a)
	fmt.Scan(&b)
	fmt.Scan(&c)
	var sred = (a + b + c) / 3
	fmt.Println(sred)
}
