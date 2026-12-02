package main

import "fmt"

type Stringer interface {
	String() string
}

type Book struct {
	Title  string
	Author string
	Year   int
	Pages  int
}

func (b Book) String() string {
	return fmt.Sprintf("«%s» — %s (%d г., %d стр.)",
		b.Title, b.Author, b.Year, b.Pages)
}

func main() {
	b := Book{
		Title:  "Тихий Дэн",
		Author: "Озон",
		Year:   2025,
		Pages:  104,
	}

	fmt.Println(b.String())
}
