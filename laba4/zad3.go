package main

import "fmt"

func main() {
	cards := map[string]int{"Aboba": 54, "Valakas": 36, "Ioi": 39}
	fmt.Println(cards)
	var c string
	fmt.Scan(&c)
	delete(cards, c)
	fmt.Println(cards)
}
