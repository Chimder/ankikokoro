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
	"strings"
)

const (
	audioURL  = "http://localhost:8880/v1/audio/speech"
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
		err := GetWordCard(&deck[i])
		if err != nil {
			fmt.Printf("skip [%s]: %v\n", deck[i].Word, err)
			continue
		}
		c := deck[i]

		examples := formatList(c.Examples)
		phrases := strings.Join(c.Phrases, ", ")

		err = w.Write([]string{
			c.Word,
			c.Back,
			c.Definition,
			examples,
			phrases,
		})
		if err != nil {
			fmt.Printf("err write [%s]: %v\n", c.Word, err)
		}
	}

	fmt.Println("Okk")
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
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
	Format string `json:"format,omitempty"`
}

type OllamaResponse struct {
	Response string `json:"response"`
}

func cleanJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	return strings.TrimSpace(raw)
}

func GetWordCard(c *Card) error {
	reqBody := OllamaRequest{
		Model:  "qwen3:8b",
		Prompt: buildPrompt(c.Word),
		Stream: false,
		Format: "json",
	}

	body, _ := json.Marshal(reqBody)
	resp, err := http.Post(ollamaURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("err run ollama: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var ollamaResp OllamaResponse
	if err := json.Unmarshal(respBody, &ollamaResp); err != nil {
		return fmt.Errorf("err unmarshal ollama: %w", err)
	}

	cleaned := cleanJSON(ollamaResp.Response)

	var wordData WordData
	if err := json.Unmarshal([]byte(cleaned), &wordData); err != nil {
		fmt.Printf("RAW [%s]: %s\n", c.Word, ollamaResp.Response)
		return fmt.Errorf("err unmarshal wordData: %w", err)
	}

	if wordData.Definition == "" {
		return fmt.Errorf("empty def [%s]", c.Word)
	}
	if len(wordData.Examples) == 0 {
		return fmt.Errorf("empty exmp [%s]", c.Word)
	}
	if len(wordData.Phrases) == 0 {
		return fmt.Errorf("empty phr [%s]", c.Word)
	}

	c.Definition = strings.Trim(wordData.Definition, `"`)
	c.Examples = wordData.Examples
	c.Phrases = wordData.Phrases

	return nil
}

func buildPrompt(word string) string {
	return fmt.Sprintf(`You are a dictionary API. Provide details for the English word or phrase: "%s".
Return ONLY a valid JSON object. No markdown, no backticks, no conversational text.

Expected JSON structure to fill:
{
  "definition": "Short, clear definition in simple English (1 sentence)",
  "examples": [
    "Short casual sentence 1",
    "Short casual sentence 2",
    "Short casual sentence 3",
    "Short casual sentence 4",
    "Short casual sentence 5"
  ],
  "phrases": [
    "Short phrase 1",
    "Short phrase 2",
    "Short phrase 3",
    "Short phrase 4",
    "Short phrase 5"
  ]
}

Strict Rules:
1. Do NOT copy the placeholder text. Generate actual data for "%s".
2. "definition" must be a simple, brief explanation.
3. MANDATORY: Every single sentence in "examples" MUST explicitly contain the target word/phrase "%s" (or its naturally conjugated form). You are strictly forbidden from replacing it with synonyms or related expressions. Sentences must be short and casual (4-8 words).
4. MANDATORY: Every single item in "phrases" MUST be a natural 2-4 word collocation or expression that explicitly includes the target word/phrase "%s" itself. No synonyms allowed.
5. Diversity Rule: "examples" and "phrases" must be different. Do NOT just turn the items from your "phrases" list into full sentences for your "examples" list. Use different nouns, verbs, and contexts for each list.
6. Grammar & Conjugation Rule: You CAN and SHOULD conjugate verbs naturally. For example, for "be supposed to" use "I'm supposed to", "was supposed to"; for "bring up" use "brought up", "bringing up"; for "go ahead" use "go ahead", "went ahead". The word must be present, but grammatically correct.
7. Output ONLY the raw JSON, nothing else.`, word, word, word, word)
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
