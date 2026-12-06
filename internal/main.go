package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	audioURL    = "http://localhost:8880/v1/audio/speech"
	mediaDir    = "./collection.media"
	inputFile   = "words.txt"
	outputFile  = "anki_import.tsv"
	soundMarker = "[sound:s_"
)

type AudioRequest struct {
	Model          string  `json:"model"`
	Input          string  `json:"input"`
	Voice          string  `json:"voice"`
	ResponseFormat string  `json:"response_format"`
	Speed          float64 `json:"speed"`
}

var (
	httpClient = &http.Client{Timeout: 60 * time.Second}
	tagRe      = regexp.MustCompile(`<[^>]*>`)
	spaceRe    = regexp.MustCompile(`\s+`)
)

func main() {
	if err := os.MkdirAll(mediaDir, os.ModePerm); err != nil {
		panic(err)
	}

	words, total, err := LoadWordsWithoutSound(inputFile)
	if err != nil {
		panic(err)
	}
	fmt.Printf("records in file: %d, without sound: %d\n", total, len(words))

	out, err := os.Create(outputFile)
	if err != nil {
		panic(err)
	}
	defer out.Close()

	w := bufio.NewWriter(out)
	defer w.Flush()

	ok, skipped := 0, 0

	for i, word := range words {
		fileName := fmt.Sprintf("s_%s.mp3", sanitizeFileName(word))
		filePath := filepath.Join(mediaDir, fileName)

		if _, err := os.Stat(filePath); err != nil {
			audio, err := FetchAudio(word)
			if err != nil {
				fmt.Printf("[%d/%d] skip [%s]: %v\n", i+1, len(words), word, err)
				skipped++
				continue
			}
			if err := os.WriteFile(filePath, audio, 0644); err != nil {
				fmt.Printf("[%d/%d] write file [%s]: %v\n", i+1, len(words), word, err)
				skipped++
				continue
			}
		}

		if _, err := fmt.Fprintf(w, "%s\t[sound:%s]\n", word, fileName); err != nil {
			fmt.Printf("err write [%s]: %v\n", word, err)
			skipped++
			continue
		}
		w.Flush()

		ok++
		fmt.Printf("[%d/%d] ok: %s\n", i+1, len(words), word)
	}

	fmt.Printf("Done. ok=%d skipped=%d\n", ok, skipped)
}


func cleanWord(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = tagRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, `""`, `"`)
	s = strings.Trim(s, `" `)
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.ToLower(strings.TrimSpace(s))
}


func LoadWordsWithoutSound(filename string) (words []string, total int, err error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 10*1024*1024)

	seen := make(map[string]struct{})
	first := true

	for scanner.Scan() {
		line := scanner.Text()
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
			first = false
		}
		line = strings.TrimRight(line, "\r")

		if !strings.Contains(line, "\t") {
			continue
		}
		total++

		if strings.Contains(line, soundMarker) {
			continue
		}

		word := cleanWord(strings.SplitN(line, "\t", 2)[0])
		if word == "" {
			continue
		}
		if _, dup := seen[word]; dup {
			continue
		}
		seen[word] = struct{}{}

		words = append(words, word)
	}

	if err := scanner.Err(); err != nil {
		return nil, 0, err
	}
	return words, total, nil
}

func FetchAudio(word string) ([]byte, error) {
	body, err := json.Marshal(AudioRequest{
		Model:          "kokoro",
		Input:          strings.TrimSpace(word) + ".",
		Voice:          "af_sarah",
		ResponseFormat: "mp3",
		Speed:          1.0,
	})
	if err != nil {
		return nil, err
	}

	resp, err := httpClient.Post(audioURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty audio")
	}
	return data, nil
}


func sanitizeFileName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return -1
		}
		return r
	}, s)
}
