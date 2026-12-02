package main

import (
	"bufio"
	"fmt"
	"os"
	"sync"
	"time"
)

type Job struct {
	LineNum int
	Text    string
}

type Result struct {
	WorkerID int
	LineNum  int
	Original string
	Reversed string
}

func reverseString(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

func worker(id int, jobs <-chan Job, results chan<- Result, wg *sync.WaitGroup) {
	defer wg.Done()
	for job := range jobs {
		time.Sleep(50 * time.Millisecond)
		results <- Result{
			WorkerID: id,
			LineNum:  job.LineNum,
			Original: job.Text,
			Reversed: reverseString(job.Text),
		}
	}
}

func createSampleFile(filename string) error {
	content := "Привет, мир!\nГорутины и каналы\nПул воркеров в Go\nРабота 6\nСинхронизация потоков\nМногопоточность"
	return os.WriteFile(filename, []byte(content), 0644)
}

func main() {
	inputFile := "input.txt"
	outputFile := "output.txt"

	if err := createSampleFile(inputFile); err != nil {
		fmt.Println("Ошибка создания файла:", err)
		return
	}

	var numWorkers int
	fmt.Print("Введите количество воркеров: ")
	_, err := fmt.Scan(&numWorkers)
	if err != nil || numWorkers <= 0 {
		numWorkers = 3
		fmt.Println("Используется значение по умолчанию: 3 воркера")
	}

	jobs := make(chan Job, 100)
	results := make(chan Result, 100)
	var wg sync.WaitGroup

	for w := 1; w <= numWorkers; w++ {
		wg.Add(1)
		go worker(w, jobs, results, &wg)
	}

	file, err := os.Open(inputFile)
	if err != nil {
		fmt.Println("Ошибка открытия файла:", err)
		return
	}

	scanner := bufio.NewScanner(file)
	lineNum := 1
	for scanner.Scan() {
		jobs <- Job{LineNum: lineNum, Text: scanner.Text()}
		lineNum++
	}
	file.Close()
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	outFile, err := os.Create(outputFile)
	if err != nil {
		fmt.Println("Ошибка создания итогового файла:", err)
		return
	}
	defer outFile.Close()

	fmt.Println("\nРезультаты работы пула воркеров")
	for res := range results {
		logLine := fmt.Sprintf("Воркер #%d Строка %d: %-23s - %s\n",
			res.WorkerID, res.LineNum, res.Original, res.Reversed)
		fmt.Print(logLine)
		outFile.WriteString(logLine)
	}
	fmt.Printf("\nРезультаты также сохранены в файл %s\n", outputFile)
}
