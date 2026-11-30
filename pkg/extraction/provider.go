package extraction

import (
	"context"

	"github.com/fernangcortes/ponto-real-go/pkg/models"
)

// ProviderOpenRouter é o único provedor de extração. A API direta do Gemini
// saiu em 2026-11-30: os modelos do Google continuam disponíveis pelo
// OpenRouter, com uma chave só para todos os fornecedores.
const ProviderOpenRouter = "openrouter"

// ModelosDoProvedor devolve o catálogo do provedor. Provedor desconhecido
// devolve nil, e nenhum modelo é considerado válido.
func ModelosDoProvedor(provider string) []ModelOption {
	if provider == ProviderOpenRouter {
		return OpenRouterModels()
	}
	return nil
}

// ModeloPadrao é o modelo usado quando o front-end não escolhe nenhum.
// É sempre o primeiro do catálogo, que por convenção é o recomendado.
func ModeloPadrao(provider string) string {
	modelos := ModelosDoProvedor(provider)
	if len(modelos) == 0 {
		return ""
	}
	return modelos[0].ID
}

// ModeloValido informa se o modelo pertence ao catálogo do provedor.
func ModeloValido(provider, model string) bool {
	for _, m := range ModelosDoProvedor(provider) {
		if m.ID == model {
			return true
		}
	}
	return false
}

// NomeAmigavel devolve o nome do provedor como aparece para o usuário.
func NomeAmigavel(provider string) string {
	if provider == ProviderOpenRouter {
		return "OpenRouter"
	}
	return provider
}

// Extractor é a interface para extração de dados de folhas de ponto.
// Permite trocar a implementação (Gemini Vision, Document AI, etc.) sem alterar o resto do código.
type Extractor interface {
	// Extract recebe os bytes do arquivo e seu MIME type, retorna um Timesheet estruturado.
	//
	// O ctx cancela a chamada ao provedor: sem ele, fechar a aba deixava o
	// servidor esperando até 120s por tentativa, três vezes.
	Extract(ctx context.Context, fileBytes []byte, mimeType string) (*models.Timesheet, error)
}

// OpenRouterModels retorna os modelos disponíveis via OpenRouter.
//
// Critério da lista (revisada em 2026-11-30 contra openrouter.ai/api/v1/models):
// só modelos que leem imagem e aceitam response_format, e só da faixa
// flash/lite/haiku ou gratuitos — nunca os de ponta (Pro, Opus, Sonnet).
// Preços em US$ por milhão de tokens, entrada/saída, na data da revisão.
//
// Todos os desta lista leram certo a ficha real de outubro/2026 (21 de 21
// horários, 20 de 20 observações). O Gemma 4 31B gratuito ficou de fora:
// falhou nas cinco chamadas do teste com "Provider returned error".
func OpenRouterModels() []ModelOption {
	return []ModelOption{
		{
			// US$ 0,30 / 2,50. Lê PDF nativamente.
			ID:          "google/gemini-3.5-flash-lite",
			Name:        "⚡ Gemini 3.5 Flash Lite",
			Description: "Recomendado. Geração mais nova do Flash Lite: rápido, barato e lê PDF nativamente.",
			Speed:       "Rápido",
		},
		{
			// US$ 0,825 / 4,125. O mais caro da lista, ainda na faixa Flash.
			ID:          "google/gemini-3.8-flash",
			Name:        "🎯 Gemini 3.8 Flash",
			Description: "O Flash mais novo e mais preciso. Para folhas difíceis: foto torta, digitalização ruim.",
			Speed:       "Rápido",
		},
		{
			// US$ 0,25 / 1,50.
			ID:          "google/gemini-3.1-flash-lite",
			Name:        "⚡ Gemini 3.1 Flash Lite",
			Description: "O Gemini mais barato. Bom para folhas com layout padrão.",
			Speed:       "Rápido",
		},
		{
			// US$ 0,10 / 0,50. Lê PDF nativamente.
			ID:          "anthropic/claude-haiku-5.5",
			Name:        "🧠 Claude Haiku 5.5",
			Description: "O Claude rápido e barato. Muito fiel ao formato JSON pedido e lê PDF nativamente.",
			Speed:       "Rápido",
		},
		{
			// US$ 0,051 / 0,567. Só imagem: PDF passa pelo conversor do OpenRouter.
			ID:          "deepseek/deepseek-v4.1-flash",
			Name:        "🐋 DeepSeek V4.1 Flash",
			Description: "Muito barato, com visão. Prefira enviar imagem; PDF é convertido pelo OpenRouter antes.",
			Speed:       "Rápido",
		},
		{
			// US$ 0,0356 / 0,0815. O pago mais barato da lista; lento no teste
			// de 2026-11-30 (~150 s), embora tenha acertado tudo.
			ID:          "z-ai/glm-5.3-flash",
			Name:        "🐢 GLM 5.3 Flash",
			Description: "O pago mais barato da lista, com visão, mas lento (pode passar de 2 minutos). PDF é convertido pelo OpenRouter antes.",
			Speed:       "Lento",
		},
		{
			// US$ 0,15 / 0,60.
			ID:          "minimax/minimax-m3.1-flash",
			Name:        "⚡ MiniMax M3.1 Flash",
			Description: "Barato, com visão. Só imagem: PDF é convertido pelo OpenRouter antes.",
			Speed:       "Rápido",
		},
		{
			// US$ 0,03 / 0,13. Lento no teste de 2026-11-30 (~95 s).
			ID:          "qwen/qwen3.7-flash",
			Name:        "⚡ Qwen 3.7 Flash",
			Description: "Muito barato, com visão nativa e 1M de contexto. Pode demorar mais que os outros.",
			Speed:       "Variável",
		},
		{
			ID:          "nvidia/nemotron-3.5-super-vl:free",
			Name:        "🆓 Nemotron 3.5 Super VL",
			Description: "Gratuito, feito para documentos e tabelas. Sujeito aos limites de uso da camada free.",
			Speed:       "Variável",
		},
	}
}

// ModelOption descreve um modelo disponível para o front-end.
type ModelOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Speed       string `json:"speed"`
}
