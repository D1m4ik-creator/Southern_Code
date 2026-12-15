package assistant

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/llm"
	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

const reportPrompt = policy + `
Составь связное резюме для отчёта о работе стажёра по принятым этапам.
Кратко опиши выполненные действия, связь между этапами, результат и ограничения.
Не считай всю работу завершённой, если принята только часть этапов.
Не перечисляй числовые параметры, они будут добавлены из оригинала.
Не приписывай стажёру неописанные действия и не заявляй о проверке файлов.
Ответь обычным текстом без заголовков, Markdown и JSON, до пяти абзацев.`

// ReportSummary shares only a bounded projection of published work with the model.
func (e Engine) ReportSummary(ctx context.Context, t *mentor.Task) (string, error) {
	type result struct {
		Title  string
		Fields []string
	}
	var accepted []result
	for _, stage := range t.Stages {
		if stage.Status != mentor.Accepted {
			continue
		}
		item := result{Title: stage.Title}
		for _, f := range stage.Fields {
			if v := stage.Latest().Work.Fields[f.ID]; v != "" {
				item.Fields = append(item.Fields, f.Label+" — "+mentor.Short(v, 500))
			}
		}
		accepted = append(accepted, item)
	}
	if len(accepted) == 0 {
		return "", mentor.ErrState
	}
	if e.Model == nil {
		return "", ErrProvider
	}
	// Divide the context budget evenly so later stages are represented too.
	for i, item := range accepted {
		remaining := 16000 / len(accepted)
		for j, v := range item.Fields {
			budget := remaining / (len(item.Fields) - j)
			accepted[i].Fields[j] = mentor.Short(v, budget)
			remaining -= len([]rune(accepted[i].Fields[j]))
			if remaining < 0 {
				remaining = 0
			}
		}
	}
	data, err := json.Marshal(map[string]any{"task": t.Title, "stage_count": len(t.Stages), "accepted": accepted})
	if err != nil {
		return "", err
	}
	text, err := e.complete(ctx, []llm.Message{
		{Role: "system", Content: reportPrompt},
		{Role: "user", Content: string(data)},
	}, nil)
	text = strings.TrimSpace(text)
	if err != nil {
		return "", err
	}
	if text == "" || !mentor.ValidText(text, 12000) {
		return "", ErrProvider
	}
	return text, nil
}
