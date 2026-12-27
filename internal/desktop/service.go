package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"instrument-workbench/internal/catalog"
	"instrument-workbench/internal/fileio"
	"instrument-workbench/internal/pythonblock"
	"instrument-workbench/internal/workflow"
)

type Service struct {
	store  *catalog.Store
	engine workflow.Engine
	python pythonblock.Runner
	mu     sync.Mutex
	cancel context.CancelFunc
}

func NewService(store *catalog.Store, python pythonblock.Runner) *Service {
	operations := workflow.Operations()
	operations["file"] = fileio.Read
	operations["export"] = fileio.Export
	operations["python"] = python.Operation
	return &Service{store: store, engine: workflow.Engine{Operations: operations}, python: python}
}

func (s *Service) Templates(ctx context.Context) ([]workflow.Template, error) {
	return s.store.Templates(ctx)
}

func (s *Service) SaveTemplate(ctx context.Context, item workflow.Template) error {
	return s.store.SaveTemplate(ctx, item)
}

func (s *Service) Projects(ctx context.Context) ([]catalog.ProjectTitle, error) {
	return s.store.Projects(ctx)
}

func (s *Service) OpenProject(ctx context.Context, id string) (json.RawMessage, error) {
	return s.store.Project(ctx, id)
}

func (s *Service) SaveProject(ctx context.Context, document json.RawMessage) error {
	return s.store.SaveProject(ctx, document)
}

func (s *Service) TestPython(ctx context.Context, template workflow.Template, data string) (string, error) {
	if err := workflow.ValidatePython(template); err != nil {
		return "", err
	}
	var input map[string][]float64
	if err := json.Unmarshal([]byte(data), &input); err != nil {
		return "", err
	}
	result, output, err := s.python.Run(ctx, template, template.Defaults, input)
	if err != nil {
		return "", err
	}
	values := make(map[string][]float64, len(result))
	for name, stream := range result {
		values[name] = make([]float64, 0, len(stream))
		for _, sample := range stream {
			values[name] = append(values[name], sample.Value)
		}
	}
	preview, err := json.MarshalIndent(values, "", "  ")
	return strings.TrimSpace(string(preview) + "\n" + output), err
}

func (s *Service) Run(ctx context.Context, graph workflow.Graph) (workflow.Result, error) {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return workflow.Result{}, errors.New("обработка уже выполняется")
	}
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
		cancel()
	}()
	for i := range graph.Blocks {
		block := &graph.Blocks[i]
		template, err := s.store.Template(ctx, block.Template.ID, block.Template.Version)
		if err != nil {
			return workflow.Result{}, err
		}
		for key, value := range block.Params {
			if _, allowed := template.Defaults[key]; allowed {
				template.Defaults[key] = value
			}
		}
		block.Template, block.Params = template, template.Defaults
	}
	result, err := s.engine.Run(ctx, graph)
	if errors.Is(err, context.Canceled) {
		return result, errors.New("обработка отменена")
	}
	return result, err
}

func (s *Service) CancelRun() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Service) ChooseFile(output bool) (string, error) {
	dialog := application.Get().Dialog
	if output {
		return dialog.SaveFile().SetFilename("result.json").AddFilter("JSON", "*.json").PromptForSingleSelection()
	}
	return dialog.OpenFile().AddFilter("Данные JSON и BIN", "*.json;*.bin").PromptForSingleSelection()
}
