package main

import "fmt"

func main() {
	cards := map[string]int{"Aboba": 54, "Valakas": 36}
	var a string
	var b int
	fmt.Scan(&a)
	fmt.Scan(&b)
	cards[a] = b
	fmt.Println(cards)
}
