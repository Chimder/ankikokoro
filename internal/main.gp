package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	audioURL  = "http://localhost:8800/v1/audio/speech"
	ollamaURL = "http://localhost:11434/api/generate"
	mediaDir  = "./collection.media"
)

type WordData struct {
	Definition string   `json:"definition"`
	Examples   []string `json:"examples"`
	Phrases    []string `json:"phrases"`
}

type Card struct {
	Word       string
	Back       string
	Definition string
	Examples   []string
	Phrases    []string
}

func main() {
	os.MkdirAll(mediaDir, os.ModePerm)

	out, err := os.Create("anki_import.tsv")
	if err != nil {
		panic(err)
	}
	defer out.Close()

	w := csv.NewWriter(out)
	w.Comma = '\t'
	defer w.Flush()

	deck, err := LoadDeck("words.txt")
	if err != nil {
		panic(err)
	}

	for i := range deck {
		// err := GetWordCard(&deck[i])
		// if err != nil {
		// 	fmt.Printf("skip [%s]: %v\n", deck[i].Word, err)
		// 	continue
		// }
		c := deck[i]

		audio, err := FetchAudio(c.Word)
		if err != nil {
			fmt.Printf("skip: %v\n", err)
			continue
		}

		fileName := fmt.Sprintf("s_%s.mp3", strings.ToLower(strings.TrimSpace(c.Word)))
		os.WriteFile(filepath.Join(mediaDir, fileName), audio, 0644)
		err = w.Write([]string{strings.ToLower(c.Word), strings.ToLower(c.Back), (fmt.Sprintf("[sound:%s]", fileName))})

		// examples := formatList(c.Examples)
		// phrases := strings.ToLower(strings.Join(c.Phrases, ", "))

		// err = w.Write([]string{
		// 	c.Word,
		// 	c.Back,
		// 	// c.Definition,
		// 	// examples,
		// 	// phrases,
		// 	fmt.Sprintf("[sound:%s]", fileName),
		// })
		if err != nil {
			fmt.Printf("err write [%s]: %v\n", c.Word, err)
		}
	}

	fmt.Println("Okk")
}

func FetchAudio(word string) ([]byte, error) {
	cleanInput := strings.TrimSpace(word) + "."

	body, _ := json.Marshal(AudioRequest{
		Model:          "kokoro",
		Input:          cleanInput,
		Voice:          "af_sarah",
		ResponseFormat: "mp3",
		Speed:          1.0,
	})

	resp, err := http.Post(audioURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

type AudioRequest struct {
	Model          string  `json:"model"`
	Input          string  `json:"input"`
	Voice          string  `json:"voice"`
	ResponseFormat string  `json:"response_format"`
	Speed          float64 `json:"speed"`
}

func formatList(items []string) string {
	var sb strings.Builder
	for i, item := range items {
		item = strings.Trim(item, `"`)
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if i > 0 {
			sb.WriteString("<br>")
		}
		fmt.Fprintf(&sb, "%d. %s", i+1, item)
	}
	return sb.String()
}

type OllamaRequest struct {
	Model   string `json:"model"`
	Prompt  string `json:"prompt"`
	Stream  bool   `json:"stream"`
	Format  string `json:"format,omitempty"`
	Think   bool   `json:"think"`
	Context []int  `json:"context"`
}

type OllamaResponse struct {
	Response string `json:"response"`
}

func GetWordCard(c *Card) error {
	reqBody := OllamaRequest{
		Model:   "qwen2.5:7b",
		Prompt:  buildPrompt(c.Word),
		Stream:  false,
		Format:  "json",
		Think:   false,
		Context: []int{},
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	resp, err := http.Post(ollamaURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("err run ollama: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read ollama response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama http %s: %s", resp.Status, string(respBody))
	}

	var ollamaResp OllamaResponse
	if err := json.Unmarshal(respBody, &ollamaResp); err != nil {
		return fmt.Errorf("err unmarshal ollama: %w; body=%s", err, string(respBody))
	}

	data := strings.TrimSpace(ollamaResp.Response)

	data = strings.TrimPrefix(data, "```json")
	data = strings.TrimPrefix(data, "```")
	data = strings.TrimSuffix(data, "```")
	data = strings.TrimSpace(data)

	if !json.Valid([]byte(data)) {
		return fmt.Errorf("invalid JSON for %q: %q", c.Word, data)
	}

	var wordData WordData
	if err := json.Unmarshal([]byte(data), &wordData); err != nil {
		return fmt.Errorf("err unmarshal wordData: %w; data=%q", err, data)
	}

	if wordData.Definition == "" {
		return fmt.Errorf("empty def [%s]", c.Word)
	}
	if len(wordData.Examples) == 0 {
		return fmt.Errorf("empty exmp [%s]", c.Word)
	}
	// if len(wordData.Phrases) == 0 {
	// 	return fmt.Errorf("empty phr [%s]", c.Word)
	// }

	c.Definition = strings.Trim(wordData.Definition, `"`)
	c.Examples = wordData.Examples
	// c.Phrases = wordData.Phrases

	return nil
}

func buildPrompt(word string) string {
	isPhrasal := strings.Contains(word, " ")

	phrasalHint := ""
	if isPhrasal {
		phrasalHint = fmt.Sprintf(`
PHRASAL VERB NOTE for "%s":
- Conjugate freely: use all natural forms across the 7 sentences.
- Cover different tenses and subjects: present, past, negative, question forms.
  GOOD variety: "go ahead", "went ahead", "going ahead", "didn't go ahead", "shall we go ahead"
- Every sentence MUST contain a recognisable form of "%s".
`, word, word)
	}

	return fmt.Sprintf(`You are a dictionary API. Your ONLY task is to generate data for: "%s".

CRITICAL FOCUS RULE: Every example sentence MUST contain "%s" (or its conjugated form).
You are strictly forbidden from using words or phrases belonging to any other dictionary entry.
If you catch yourself writing about anything other than "%s" — stop and rewrite it.
%s
Return ONLY this JSON structure filled with real data for "%s":
{
  "definition": "...",
  "examples": ["...", "...", "...", "...", "...", "...", "..."]
}

Rules:
1. DEFINITION — 1 sentence, max 15 words, plain simple English. No jargon.

2. EXAMPLES — exactly 7 sentences, each containing "%s" in a grammatically correct form.
   - Conjugate freely to match tense and subject.
   - The root form of "%s" must be clearly recognisable in every sentence.
   - Cover varied contexts: work, home, relationships, everyday situations.
   - Forbidden: synonyms, related expressions, words from other dictionary entries.
   - Length: 5-10 words per sentence. Tone: casual, everyday speech.

3. OUTPUT — raw JSON only. No explanation, no markdown, no backticks.`,
		word,
		word,
		word,
		phrasalHint,
		word,
		word,
		word,
	)
}

func LoadDeck(filename string) ([]Card, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var deck []Card

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}

		deck = append(deck, Card{
			Word: strings.TrimSpace(parts[0]),
			Back: strings.TrimSpace(parts[1]),
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return deck, nil
}
