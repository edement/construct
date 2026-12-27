package pythonblock

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"instrument-workbench/internal/workflow"
)

//go:embed runner.py
var script string

const maxResultBytes = 32 << 20

type Runner struct {
	Executable string
	TempDir    string
}

type request struct {
	Code    string               `json:"code"`
	Inputs  map[string][]float64 `json:"inputs"`
	Params  map[string]string    `json:"params"`
	Outputs []string             `json:"outputs"`
}

func (r Runner) Operation(ctx context.Context, block workflow.Block, input workflow.Streams) (workflow.Outcome, error) {
	values := make(map[string][]float64, len(input))
	for name, stream := range input {
		data := make([]float64, 0, len(stream))
		for _, sample := range stream {
			data = append(data, sample.Value)
		}
		values[name] = data
	}
	output, log, err := r.Run(ctx, block.Template, block.Params, values)
	return workflow.Outcome{Streams: output, Warning: log}, err
}

func (r Runner) Run(ctx context.Context, template workflow.Template, params map[string]string, input map[string][]float64) (workflow.Streams, string, error) {
	if len(input) != len(template.Inputs) {
		return nil, "", errors.New("тестовые данные должны содержать все объявленные входы")
	}
	for _, name := range template.Inputs {
		if input[name] == nil {
			return nil, "", fmt.Errorf("вход «%s» должен содержать массив чисел", name)
		}
	}
	if _, err := os.Stat(r.Executable); err != nil {
		return nil, "", errors.New("среда Python отсутствует рядом с приложением")
	}
	dir, err := os.MkdirTemp(r.TempDir, "python-block-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	requestPath := filepath.Join(dir, "input.json")
	resultPath := filepath.Join(dir, "result.json")
	data, err := json.Marshal(request{template.Code, input, params, template.Outputs})
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxResultBytes {
		return nil, "", errors.New("входные данные Python-блока превышают 32 МиБ")
	}
	if err := os.WriteFile(requestPath, data, 0600); err != nil {
		return nil, "", err
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, r.Executable, "-I", "-X", "utf8", "-c", script, requestPath, resultPath)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.WaitDelay = time.Second
	var logs limitedLog
	cmd.Stdout, cmd.Stderr = &logs, &logs
	err = cmd.Run()
	log := strings.TrimSpace(logs.String())
	if runCtx.Err() != nil {
		return nil, "", fmt.Errorf("Python-блок остановлен: %w", runCtx.Err())
	}
	if err != nil {
		return nil, "", fmt.Errorf("ошибка Python: %s (%w)", log, err)
	}
	info, err := os.Stat(resultPath)
	if err != nil {
		return nil, log, err
	}
	if info.Size() > maxResultBytes {
		return nil, log, errors.New("результат Python-блока превышает 32 МиБ")
	}
	raw, err := os.ReadFile(resultPath)
	if err != nil {
		return nil, log, err
	}
	streams, err := decodeOutputs(raw, template.Outputs)
	return streams, log, err
}

func decodeOutputs(raw []byte, outputs []string) (workflow.Streams, error) {
	var ports map[string]json.RawMessage
	if err := json.Unmarshal(raw, &ports); err != nil {
		return nil, err
	}
	result := make(workflow.Streams)
	for _, name := range outputs {
		var values []*float64
		if err := json.Unmarshal(ports[name], &values); err != nil || values == nil {
			return nil, fmt.Errorf("выход «%s» должен содержать массив чисел", name)
		}
		samples := make([]workflow.Sample, 0, len(values))
		for _, value := range values {
			if value == nil {
				return nil, fmt.Errorf("выход «%s» содержит пустое значение", name)
			}
			samples = append(samples, workflow.Sample{Value: *value})
		}
		result[name] = samples
	}
	return result, nil
}

type limitedLog struct {
	strings.Builder
}

func (log *limitedLog) Write(data []byte) (int, error) {
	const limit = 16 << 10
	count := min(len(data), limit-log.Len())
	if count > 0 {
		_, _ = log.Builder.Write(data[:count])
	}
	return len(data), nil
}
