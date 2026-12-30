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
	Code    string            `json:"code"`
	Inputs  map[string]any    `json:"inputs"`
	Params  map[string]string `json:"params"`
	Outputs []string          `json:"outputs"`
}

func (r Runner) Operation(ctx context.Context, block workflow.Block, input workflow.Streams, tables map[string]workflow.Table) (workflow.Outcome, error) {
	values := make(map[string]any, len(input)+len(tables))
	for name, stream := range input {
		data := make([]float64, 0, len(stream))
		for _, sample := range stream {
			data = append(data, sample.Value)
		}
		values[name] = data
	}
	for name, table := range tables {
		values[name] = table.Records(len(table.Rows))
	}
	return r.Run(ctx, block.Template, block.Params, values)
}

func (r Runner) Run(ctx context.Context, template workflow.Template, params map[string]string, input map[string]any) (workflow.Outcome, error) {
	if len(input) != len(template.Inputs) {
		return workflow.Outcome{}, errors.New("тестовые данные должны содержать все объявленные входы")
	}
	for _, name := range template.Inputs {
		if input[name] == nil {
			return workflow.Outcome{}, fmt.Errorf("вход «%s» должен содержать массив чисел или записей", name)
		}
	}
	if _, err := os.Stat(r.Executable); err != nil {
		return workflow.Outcome{}, errors.New("среда Python отсутствует рядом с приложением")
	}
	dir, err := os.MkdirTemp(r.TempDir, "python-block-")
	if err != nil {
		return workflow.Outcome{}, err
	}
	defer os.RemoveAll(dir)
	requestPath := filepath.Join(dir, "input.json")
	resultPath := filepath.Join(dir, "result.json")
	data, err := json.Marshal(request{template.Code, input, params, template.Outputs})
	if err != nil {
		return workflow.Outcome{}, err
	}
	if len(data) > maxResultBytes {
		return workflow.Outcome{}, errors.New("входные данные Python-блока превышают 32 МиБ")
	}
	if err := os.WriteFile(requestPath, data, 0600); err != nil {
		return workflow.Outcome{}, err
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
		return workflow.Outcome{}, fmt.Errorf("Python-блок остановлен: %w", runCtx.Err())
	}
	if err != nil {
		return workflow.Outcome{}, fmt.Errorf("ошибка Python: %s (%w)", log, err)
	}
	info, err := os.Stat(resultPath)
	if err != nil {
		return workflow.Outcome{}, err
	}
	if info.Size() > maxResultBytes {
		return workflow.Outcome{}, errors.New("результат Python-блока превышает 32 МиБ")
	}
	raw, err := os.ReadFile(resultPath)
	if err != nil {
		return workflow.Outcome{}, err
	}
	result, err := decodeOutputs(raw, template.Outputs)
	result.Warning = log
	return result, err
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
