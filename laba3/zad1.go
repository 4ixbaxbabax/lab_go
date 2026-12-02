package main

import (
	"fmt"
	"laba3/mathutils"
	"laba3/stringutils"
)

func main() {
	var a int
	fmt.Scan(&a)
	factorial := mathutils.Factorial(a)
	if a < 0 {
		fmt.Println("Отрицательное число")
	} else {
		fmt.Println(factorial)
	}
	var b string
	fmt.Scan(&b)
	rev := stringutils.Reverse(b)
	fmt.Println(rev)
}
