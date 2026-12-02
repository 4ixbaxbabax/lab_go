package main

import "fmt"

func Add(people map[string]int) int {
	var a string
	var b int
	var c int
	var d int
	fmt.Scan(&a)
	fmt.Scan(&b)
	people[a] = b
	for _, value := range people {
		c += value
		d++
	}
	return c / d
}

func main() {
	cards := map[string]int{"Aboba": 54, "Valakas": 36}
	fmt.Println(Add(cards))
}
