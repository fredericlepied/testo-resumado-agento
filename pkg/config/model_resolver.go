package config

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Model represents a model from the API
type Model struct {
	ID     string `json:"id"`
	Object string `json:"object"`
}

// ModelsResponse represents the response from /v1/models endpoint
type ModelsResponse struct {
	Object string  `json:"object"`
	Data   []Model `json:"data"`
}

// ResolveModel attempts to resolve a model name/substring to the full model path
func ResolveModel(baseURL, modelPattern string, httpClient *http.Client) (string, error) {
	// If the model pattern looks like a full path, return as-is
	if strings.HasPrefix(modelPattern, "/") {
		return modelPattern, nil
	}

	// Query available models
	models, err := getAvailableModels(baseURL, httpClient)
	if err != nil {
		return "", fmt.Errorf("failed to get available models: %w", err)
	}

	// Find models that contain the pattern (case-insensitive)
	var matches []string
	pattern := strings.ToLower(modelPattern)
	
	for _, model := range models {
		modelName := strings.ToLower(model.ID)
		if strings.Contains(modelName, pattern) {
			matches = append(matches, model.ID)
		}
	}

	if len(matches) == 0 {
		return "", fmt.Errorf("no models found matching pattern: %s", modelPattern)
	}

	if len(matches) == 1 {
		return matches[0], nil
	}

	// If multiple matches, prefer the best quality model
	bestMatch := selectBestModel(matches)
	return bestMatch, nil
}

// ListAvailableModels returns a list of available models for debugging
func ListAvailableModels(baseURL string, httpClient *http.Client) ([]string, error) {
	models, err := getAvailableModels(baseURL, httpClient)
	if err != nil {
		return nil, err
	}

	var modelNames []string
	for _, model := range models {
		modelNames = append(modelNames, model.ID)
	}

	return modelNames, nil
}

// getAvailableModels queries the /v1/models endpoint
func getAvailableModels(baseURL string, httpClient *http.Client) ([]Model, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	url := strings.TrimSuffix(baseURL, "/") + "/models"
	
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to query models endpoint: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("models endpoint returned status %d", resp.StatusCode)
	}

	var modelsResp ModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return nil, fmt.Errorf("failed to decode models response: %w", err)
	}

	return modelsResp.Data, nil
}

// ModelScore represents a model with its quality score
type ModelScore struct {
	Model string
	Score int
}

// selectBestModel chooses the best model from a list based on quality metrics
func selectBestModel(models []string) string {
	if len(models) == 1 {
		return models[0]
	}

	// Score each model
	scores := make([]ModelScore, len(models))
	for i, model := range models {
		scores[i] = ModelScore{
			Model: model,
			Score: calculateModelScore(model),
		}
	}

	// Sort by score (highest first)
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	return scores[0].Model
}

// calculateModelScore assigns a quality score to a model based on various factors
func calculateModelScore(modelPath string) int {
	score := 0
	modelLower := strings.ToLower(modelPath)

	// Quantization quality (higher is better)
	// Q8 = 80, Q6_K = 65, Q5_K_M = 55, Q5_K = 52, Q4_K_M = 45, Q4_K = 42, Q4_0 = 40, Q3_K = 30, Q2_K = 20
	quantScores := map[string]int{
		"q8":    80,
		"q6_k":  65,
		"q5_k_m": 55,
		"q5_k":  52,
		"q4_k_m": 45,
		"q4_k":  42,
		"q4_0":  40,
		"q4":    40, // Generic Q4
		"q3_k":  30,
		"q2_k":  20,
		"q2":    15, // Generic Q2
	}

	for quant, points := range quantScores {
		if strings.Contains(modelLower, quant) {
			score += points
			break // Only count the first match
		}
	}

	// Model size (larger models typically better for complex tasks)
	sizeRegex := regexp.MustCompile(`(\d+)b`)
	if matches := sizeRegex.FindStringSubmatch(modelLower); len(matches) > 1 {
		if size, err := strconv.Atoi(matches[1]); err == nil {
			// Scale: 1B = 1 point, 7B = 7 points, 13B = 13 points, 33B = 33 points, etc.
			score += size
		}
	}

	// Model type preferences
	if strings.Contains(modelLower, "instruct") {
		score += 10 // Prefer instruction-tuned models
	}
	if strings.Contains(modelLower, "chat") {
		score += 8 // Chat models are also good
	}
	if strings.Contains(modelLower, "code") {
		score += 5 // Code models for coding tasks
	}

	// Penalize very long paths (usually cached/temporary files)
	pathLength := len(modelPath)
	if pathLength > 200 {
		score -= (pathLength - 200) / 10 // Slight penalty for very long paths
	}

	return score
}