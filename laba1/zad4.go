package main

import "fmt"

func main() {
	var a, b int
	fmt.Scan(&a)
	fmt.Scan(&b)
	var summa = a + b
	var raz = a - b
	var umnos = a * b
	var del = a / b
	var ost = a % b
	fmt.Println(summa)
	fmt.Println(raz)
	fmt.Println(umnos)
	fmt.Println(del)
	fmt.Println(ost)
}
