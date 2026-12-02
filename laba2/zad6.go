package main

import "fmt"

func average(a, b float64) float64 {
	return float64(a+b) / 2.0
}

func main() {
	var a, b float64
	fmt.Scan(&a)
	fmt.Scan(&b)
	fmt.Println(average(a, b))
}
