package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type AudioRequest struct {
	Model          string  `json:"model"`
	Input          string  `json:"input"`
	Voice          string  `json:"voice"`
	ResponseFormat string  `json:"response_format"`
	Speed          float64 `json:"speed"`
}

func FetchAudio(client *http.Client, word string) ([]byte, error) {
	body, _ := json.Marshal(AudioRequest{
		Model:          "kokoro",
		Input:          word,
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
