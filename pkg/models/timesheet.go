package models

import "time"

// ServerInfo contém os dados do servidor público extraídos da folha de frequência.
type ServerInfo struct {
	Nome      string `json:"nome"`
	CPF       string `json:"cpf"`
	Matricula string `json:"matricula"`
	Horario   string `json:"horario"` // ex: "1630 - UEG 8H (08:30H ÀS 12:00H / 13:00H ÀS 17:30H)"
	Unidade   string `json:"unidade"` // ex: "UNIDADE UNIVERSITÁRIA DE GOIÂNIA - LARANJEIRAS"
	Orgao     string `json:"orgao"`   // ex: "UNIVERSIDADE ESTADUAL DE GOIÁS - UEG"
}

// DayType classifica o tipo de dia na folha de ponto.
type DayType string

const (
	DayTypeFeriado  DayType = "feriado"
	DayTypeFolga    DayType = "folga"    // sáb/dom
	DayTypeFalta    DayType = "falta"    // dia útil sem registro e sem justificativa
	DayTypeParcial  DayType = "parcial"  // dia com ponto faltante (1-3 registros)
	DayTypeCompleto DayType = "completo" // dia com 4 pontos
	DayTypeDispensa DayType = "dispensa" // dispensa para curso, etc.
	DayTypeRecesso  DayType = "recesso"  // recesso institucional
	// DayTypeFerias marca férias homologadas: ausência autorizada, dia neutro.
	DayTypeFerias DayType = "ferias"
	// DayTypeExpedienteReduzido marca dia com jornada reduzida por decreto.
	// O ponto batido já é considerado suficiente: não gera horário automático.
	DayTypeExpedienteReduzido DayType = "expediente_reduzido"
)

// DayRecord representa um dia na folha de frequência.
type DayRecord struct {
	Dia        int     `json:"d"`
	DiaSemana  string  `json:"w"`
	Entrada1   string  `json:"e1"`
	Saida1     string  `json:"s1"`
	Entrada2   string  `json:"e2"`
	Saida2     string  `json:"s2"`
	ExpSaldo   string  `json:"es"`                   // Expediente/Saldo (E/S na tabela)
	Saldo      string  `json:"saldo"`                // Saldo Original/Extraído
	SaldoReal  string  `json:"saldo_real,omitempty"` // Saldo Calculado Matemático
	Ocorrencia string  `json:"ocor"`
	Motivo     string  `json:"mot"`
	Bloqueio   []int   `json:"o,omitempty"`    // [E1, S1, E2, S2]: 1=original(bloqueado), 0=gerado(editável)
	Tipo       DayType `json:"tipo,omitempty"` // classificação do dia

	// CargaEsperada é a jornada exigida NESTE dia, em minutos.
	// 0 = usar a carga global de RulesConfig. Informada pelo usuário em dias de
	// expediente reduzido e de dispensa, já que cada ato define uma jornada.
	CargaEsperada int `json:"carga,omitempty"`

	// LimposManualmente lista os índices de batimento ([E1,S1,E2,S2]) que o
	// usuário apagou de propósito.
	//
	// Sem esse registro não havia como deixar um horário em branco: o campo
	// gerado pelo sistema (Bloqueio == 0) era repreenchido pelo auto-preencher
	// assim que perdia o foco. Marcar o campo como "original" resolveria o
	// repreenchimento, mas o deixaria somente-leitura na próxima digitação.
	LimposManualmente []int `json:"limpos,omitempty"`

	// DayTypeOverride é o tipo de dia escolhido manualmente pelo usuário, que
	// prevalece sobre a detecção automática pela observação.
	//
	// Vive aqui, e não em MonthDayRecord, porque afeta a CLASSIFICAÇÃO do dia —
	// e portanto o cálculo. Enquanto ficou só no registro do mês, o /api/process
	// não enxergava as escolhas do usuário e classificava por conta própria.
	DayTypeOverride string `json:"day_type_override,omitempty"`

	// Revisar sinaliza que o dia precisa de conferência manual do usuário.
	Revisar       bool   `json:"revisar,omitempty"`
	RevisarMotivo string `json:"revisar_motivo,omitempty"`
}

// Timesheet representa uma folha de frequência mensal completa.
type Timesheet struct {
	Version  int         `json:"version"`
	MesAno   string      `json:"mes_ano"` // "01/2026"
	Servidor ServerInfo  `json:"servidor"`
	Dias     []DayRecord `json:"dias"`
}

// TimesheetSummary contém os totais calculados do mês.
type TimesheetSummary struct {
	SaldoTotalMinutos     int    `json:"saldo_total_minutos"`
	SaldoTotalFmt         string `json:"saldo_total_fmt"` // "+02:30" ou "-09:28" (Oficial)
	SaldoTotalRealMinutos int    `json:"saldo_total_real_minutos"`
	SaldoTotalRealFmt     string `json:"saldo_total_real_fmt"` // Matemático
	TotalFaltas           int    `json:"total_faltas"`
	DiasAjustados         int    `json:"dias_ajustados"` // qtd de dias com horário gerado
	DiasCompletos         int    `json:"dias_completos"`
}

// ProcessRequest é o payload enviado pelo front-end para processamento.
type ProcessRequest struct {
	// MesAno permite corrigir o dia da semana pelo calendário real em vez de
	// confiar no campo "w" lido do documento, que às vezes vem deslocado.
	// Vazio mantém o que veio no registro.
	MesAno string      `json:"mes_ano,omitempty"`
	Dias   []DayRecord `json:"dias"`
}

// ProcessResponse é a resposta do backend ao front-end.
type ProcessResponse struct {
	Timesheet Timesheet        `json:"timesheet"`
	Summary   TimesheetSummary `json:"summary"`
}

// RulesConfig contém as regras parametrizáveis de cálculo.
type RulesConfig struct {
	CargaHorariaDiaria int    `json:"carga_horaria_diaria_min"` // em minutos (480 = 8h)
	AlmocoMinimo       int    `json:"almoco_minimo_min"`        // em minutos (60 = 1h)
	AlmocoGeradoMin    int    `json:"almoco_gerado_min_min"`    // almoço gerado mín (60 = 1h)
	AlmocoGeradoMax    int    `json:"almoco_gerado_max_min"`    // almoço gerado máx (75 = 1h15m)
	NomeInstituicao    string `json:"nome_instituicao"`
}

// MonthDayRecord estende DayRecord com o que só diz respeito ao documento SEI.
// A escolha manual do tipo de dia mora em DayRecord, porque afeta o cálculo.
type MonthDayRecord struct {
	DayRecord

	// OcorrenciaManual sobrepõe manualmente se o dia deve aparecer como
	// ocorrência no documento SEI: nil = automático (segue Bloqueio/o),
	// true = forçar inclusão, false = forçar exclusão.
	OcorrenciaManual *bool `json:"ocorrencia_manual,omitempty"`

	// JustificativaManual é o texto de justificativa usado quando a
	// ocorrência foi incluída manualmente e não há horário gerado (Bloqueio)
	// do qual inferir a frase automaticamente.
	JustificativaManual string `json:"justificativa_manual,omitempty"`
}

// MonthData é o estado completo de um mês salvo em disco.
type MonthData struct {
	MesAno    string           `json:"mes_ano"`
	Servidor  ServerInfo       `json:"servidor"`
	Dias      []MonthDayRecord `json:"dias"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// MonthSummary é o resumo de um mês para listagem.
type MonthSummary struct {
	MesAno       string    `json:"mes_ano"`
	ServidorNome string    `json:"servidor_nome"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// AppSettings contém configurações salvas localmente.
type AppSettings struct {
	// Provider é sempre "openrouter". Um settings.json antigo pode trazer
	// "gemini" e uma gemini_api_key: o primeiro é corrigido ao carregar, a
	// segunda é ignorada e some na próxima gravação.
	Provider         string `json:"provider"`
	OpenRouterAPIKey string `json:"open_router_api_key,omitempty"`
}

// Justificativa é uma frase da biblioteca do usuário, guardada para ser
// reaproveitada em qualquer mês.
//
// O texto é guardado SEM a data — "10/07/2026 - " é reposto na hora de usar.
// Uma frase presa a uma data não serve para o mês seguinte, que é justamente o
// motivo de existir uma biblioteca.
type Justificativa struct {
	Texto string `json:"texto"`

	// Tipo é o tipo de dia em que a frase foi salva ("dispensa", "util",
	// "reduzido"). Não restringe nada: serve para ordenar a lista, pondo as
	// frases de dispensa à frente quando o dia é de dispensa.
	Tipo string `json:"tipo,omitempty"`

	// Usos conta quantas vezes a frase foi aplicada. Decide qual delas vira a
	// sugestão do dia quando há mais de uma para o mesmo tipo.
	Usos int `json:"usos,omitempty"`
}

// BibliotecaJustificativas é a coleção inteira, como vai e volta do disco.
//
// A gravação é sempre da lista completa, nunca de um item. Isso torna a
// exclusão trivial (a frase simplesmente não está na lista que chegou) e
// dispensa identificador por frase — o estado É a lista.
type BibliotecaJustificativas struct {
	Frases    []Justificativa `json:"frases"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// ValidateResponse é a resposta da validação de um dia.
type ValidateResponse struct {
	Valid   bool     `json:"valid"`
	Errors  []string `json:"errors,omitempty"`
	Worked  string   `json:"worked,omitempty"`
	Lunch   string   `json:"lunch,omitempty"`
	Balance string   `json:"balance,omitempty"`
}
