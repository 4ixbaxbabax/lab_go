package main

import "fmt"

type Person struct {
	Name string
	Age  int
}

func (p Person) Info() {
	fmt.Printf("Имя: %s, Возраст: %d\n", p.Name, p.Age)
}

func (p *Person) Birthday() {
	p.Age++
}

func main() {
	p1 := Person{"Глэк", 54}
	p1.Info()
	p2 := Person{"Бусиница", 25}
	p2.Info()
	p3 := Person{"Алексей", 40}
	p3.Birthday()
	p3.Info()
}
