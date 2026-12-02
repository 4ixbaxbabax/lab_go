package main

import "fmt"

func main() {
	var a = []string{}
	var b string
	fmt.Scan(&b)
	a = append(a, b)
	fmt.Scan(&b)
	a = append(a, b)
	fmt.Scan(&b)
	a = append(a, b)
	var max_num int = 0
	var dlinanogiu string
	for i := 0; i < len(a); i++ {
		runes := []rune(a[i])
		num := len(runes)
		if num > max_num {
			max_num = num
			dlinanogiu = string(runes)
		}
	}
	fmt.Println(dlinanogiu, max_num)
}
