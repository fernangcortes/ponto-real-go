package extraction

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/fernangcortes/ponto-real-go/pkg/apperr"
	"github.com/fernangcortes/ponto-real-go/pkg/models"
)

const openRouterAPIBase = "https://openrouter.ai/api/v1/chat/completions"

// OpenRouterExtractor implementa Extractor usando a API do OpenRouter.
type OpenRouterExtractor struct {
	APIKey string
	Model  string
	client *http.Client
	// endpoint permite apontar para um servidor de teste; vazio usa a API real.
	endpoint string
}

func (o *OpenRouterExtractor) url() string {
	if o.endpoint != "" {
		return o.endpoint
	}
	return openRouterAPIBase
}

// NewOpenRouterExtractor cria um novo extractor OpenRouter.
func NewOpenRouterExtractor(apiKey, model string) *OpenRouterExtractor {
	if model == "" {
		model = ModeloPadrao(ProviderOpenRouter)
	}
	return &OpenRouterExtractor{
		APIKey: apiKey,
		Model:  model,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

type openRouterRequest struct {
	Model          string              `json:"model"`
	Messages       []openRouterMessage `json:"messages"`
	Temperature    float64             `json:"temperature"`
	ResponseFormat *responseFormat     `json:"response_format,omitempty"`
}

type openRouterMessage struct {
	Role    string        `json:"role"`
	Content []interface{} `json:"content"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type imageUrlContent struct {
	Type     string   `json:"type"`
	ImageUrl imageUrl `json:"image_url"`
}

type imageUrl struct {
	URL string `json:"url"`
}

type fileContent struct {
	Type string   `json:"type"`
	File fileData `json:"file"`
}

type fileData struct {
	FileData string `json:"file_data"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type openRouterResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// erroPassageiro diz se vale repetir uma recusa do OpenRouter. Ele devolve o
// código HTTP no corpo do erro, e quatro códigos falam do momento, não do
// pedido: 408 (o modelo demorou), 429 (limite de uso, comum na camada free),
// 502 (o fornecedor do modelo falhou — o "Provider returned error") e 503
// (nenhum fornecedor disponível agora). Chave inválida (401), saldo (402) e
// moderação (403) não melhoram repetindo.
func erroPassageiro(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooManyRequests,
		http.StatusBadGateway, http.StatusServiceUnavailable:
		return true
	}
	return false
}

// Extract envia o arquivo (imagem ou PDF) ao OpenRouter e retorna o Timesheet estruturado.
func (o *OpenRouterExtractor) Extract(ctx context.Context, fileBytes []byte, mimeType string) (*models.Timesheet, error) {
	b64Data := base64.StdEncoding.EncodeToString(fileBytes)

	var mediaContent interface{}
	if mimeType == "application/pdf" {
		mediaContent = fileContent{
			Type: "file",
			File: fileData{
				FileData: fmt.Sprintf("data:%s;base64,%s", mimeType, b64Data),
			},
		}
	} else {
		mediaContent = imageUrlContent{
			Type: "image_url",
			ImageUrl: imageUrl{
				URL: fmt.Sprintf("data:%s;base64,%s", mimeType, b64Data),
			},
		}
	}

	reqBody := openRouterRequest{
		Model: o.Model,
		Messages: []openRouterMessage{
			{
				Role: "user",
				Content: []interface{}{
					textContent{
						Type: "text",
						Text: ExtractionPrompt,
					},
					mediaContent,
				},
			},
		},
		Temperature: 0.1,
	}

	// Forçar resposta em formato JSON para modelos suportados
	reqBody.ResponseFormat = &responseFormat{Type: "json_object"}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("erro ao serializar request: %w", err)
	}

	return comTentativas(ctx, func(ctx context.Context, tentativa int) (*models.Timesheet, error) {
		return o.tentar(ctx, jsonBody, tentativa)
	})
}

// tentar faz UMA chamada ao OpenRouter, fechando o corpo da resposta ao fim
// desta função em vez de acumular as três até o Extract terminar.
func (o *OpenRouterExtractor) tentar(ctx context.Context, jsonBody []byte, tentativa int) (*models.Timesheet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url(), bytes.NewReader(jsonBody))
	if err != nil {
		return nil, naoRepetir(fmt.Errorf("erro ao criar requisição: %w", err))
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.APIKey)
	req.Header.Set("HTTP-Referer", "https://github.com/fernangcortes/ponto-real-go")
	req.Header.Set("X-Title", "Ponto Real Go")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("erro na requisição HTTP (tentativa %d): %w", tentativa, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler resposta (tentativa %d): %w", tentativa, err)
	}

	var orResp openRouterResponse
	if err := json.Unmarshal(body, &orResp); err != nil {
		return nil, fmt.Errorf("erro ao parsear resposta do OpenRouter (tentativa %d): %w. Resposta: %s",
			tentativa, err, truncate(string(body), 500))
	}

	if orResp.Error != nil {
		apiErr := fmt.Errorf("%w — OpenRouter: %s", apperr.ErrProvedorRecusou, orResp.Error.Message)
		if !erroPassageiro(orResp.Error.Code) {
			return nil, naoRepetir(apiErr)
		}
		if orResp.Error.Code == http.StatusTooManyRequests {
			// Limite de uso: espera um pouco mais que o backoff padrão.
			if err := esperar(ctx, esperaRateLimit); err != nil {
				return nil, err
			}
		}
		return nil, apiErr
	}

	if len(orResp.Choices) == 0 || orResp.Choices[0].Message.Content == "" {
		return nil, fmt.Errorf("resposta vazia da API (tentativa %d). Resposta: %s",
			tentativa, truncate(string(body), 500))
	}

	textResponse := cleanJSONResponse(orResp.Choices[0].Message.Content)

	var timesheet models.Timesheet
	if err := json.Unmarshal([]byte(textResponse), &timesheet); err != nil {
		return nil, fmt.Errorf("resposta do OpenRouter não é JSON válido (tentativa %d): %w\nResposta: %s",
			tentativa, err, truncate(textResponse, 500))
	}

	if len(timesheet.Dias) == 0 {
		return nil, fmt.Errorf("OpenRouter retornou 0 dias (tentativa %d)", tentativa)
	}

	return &timesheet, nil
}

// cleanJSONResponse remove wrappers de markdown da resposta.
func cleanJSONResponse(s string) string {
	s = strings.TrimSpace(s)
	// Remover ```json ... ```
	if strings.HasPrefix(s, "```json") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	} else if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}
	return s
}

// truncate corta uma string para o comprimento máximo.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
