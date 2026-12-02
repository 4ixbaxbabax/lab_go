package main

import "fmt"

func main() {
	var a = []int{}
	fmt.Println(a)
	a = append(a, 54)
	a = append(a, 147)
	a = append(a, 1337)
	fmt.Println(a)
	a = append(a[:1], a[2:]...)
	fmt.Println(a)
}
