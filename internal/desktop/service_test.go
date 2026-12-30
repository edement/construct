package desktop

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"instrument-workbench/internal/catalog"
	"instrument-workbench/internal/pythonblock"
	"instrument-workbench/internal/workflow"
)

func TestSavedSchemeAndPythonVersion(t *testing.T) {
	executable := os.Getenv("WORKBENCH_TEST_PYTHON")
	if executable == "" {
		t.Skip("WORKBENCH_TEST_PYTHON is not configured")
	}
	code, err := os.ReadFile("../../examples/average.py")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	store, err := catalog.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	v1 := workflow.Template{
		ID: "average", Version: 1, Title: "Среднее", Operation: "python",
		Inputs: []string{"a", "b"}, Outputs: []string{"values"}, Code: string(code),
	}
	if err := store.SaveTemplate(ctx, v1); err != nil {
		t.Fatal(err)
	}
	v2 := v1
	v2.Version, v2.Code = 2, "def run(inputs, params): return {'values': [0]}"
	if err := store.SaveTemplate(ctx, v2); err != nil {
		t.Fatal(err)
	}
	graph := scheme("average")
	graph.Wires[2].Input = "left"
	graph.Wires[3].Input = "right"
	document, err := json.Marshal(struct {
		catalog.ProjectTitle
		workflow.Graph
	}{catalog.ProjectTitle{ID: "scheme", Title: "Проверка"}, graph})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveProject(ctx, document); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = catalog.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err = store.Project(ctx, "scheme")
	if err != nil {
		t.Fatal(err)
	}
	var restored workflow.Graph
	if err := json.Unmarshal(document, &restored); err != nil {
		t.Fatal(err)
	}
	service := NewService(store, pythonblock.Runner{Executable: executable, TempDir: dir})
	verifyRun(t, service, restored, []float64{21, 22, 23})
	alternate := `[{"time":0,"value":10},{"time":2,"value":11},{"time":4,"value":12}]`
	left := filepath.Join(dir, "replacement.json")
	if err := os.WriteFile(left, []byte(alternate), 0600); err != nil {
		t.Fatal(err)
	}
	restored.Blocks[0].Params["path"] = left
	verifyRun(t, service, restored, []float64{16, 17, 18})
}

func TestBuiltinScheme(t *testing.T) {
	store, err := catalog.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, pythonblock.Runner{})
	graph := scheme("formula")
	verifyRun(t, service, graph, []float64{21, 22, 23})
	graph.Blocks[0].Params["path"] = "missing.json"
	result, err := service.Run(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if result.Errors["left"] == "" || result.Errors["preview"] == "" {
		t.Fatalf("expected source and downstream errors, got %#v", result.Errors)
	}
}

func TestBinaryInputAndExportConflict(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	samples, err := binary.Append(nil, binary.LittleEndian, []float64{3.5, math.NaN(), -2})
	if err != nil {
		t.Fatal(err)
	}
	input, output := filepath.Join(dir, "data.bin"), filepath.Join(dir, "result.json")
	if err := os.WriteFile(input, samples, 0600); err != nil {
		t.Fatal(err)
	}
	graph := workflow.Graph{
		Blocks: []workflow.Block{
			{ID: "source", Template: workflow.Template{ID: "file", Version: 1}, Params: map[string]string{"path": input, "format": "bin"}},
			{ID: "export", Template: workflow.Template{ID: "export", Version: 1}, Params: map[string]string{"path": output}},
		},
		Wires: []workflow.Wire{{From: "source", Output: "values", To: "export", Input: "values"}},
	}
	service := NewService(store, pythonblock.Runner{})
	run := func() workflow.Result {
		t.Helper()
		result, err := service.Run(context.Background(), graph)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if result := run(); result.Warnings["source"] == "" || result.Errors["export"] != "" {
		t.Fatalf("expected one rejected value and successful export: %#v", result)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []workflow.Sample
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 2 || decoded[0].Value != 3.5 || decoded[1].Value != -2 {
		t.Fatalf("unexpected exported records: %#v", decoded)
	}
	if result := run(); result.Errors["export"] == "" {
		t.Fatal("expected an error when the destination already exists")
	}
	after, err := os.ReadFile(output)
	if err != nil || string(after) != string(data) {
		t.Fatalf("existing file changed: %v", err)
	}
}

func scheme(operation string) workflow.Graph {
	block := func(id, template string, params map[string]string) workflow.Block {
		return workflow.Block{ID: id, Template: workflow.Template{ID: template, Version: 1}, Params: params}
	}
	return workflow.Graph{
		Blocks: []workflow.Block{
			block("left", "file", map[string]string{"path": "../../examples/left.json"}),
			block("right", "file", map[string]string{"path": "../../examples/right.json"}),
			block("match", "match", map[string]string{"tolerance": "0.2"}),
			block("compute", operation, nil),
			block("preview", "preview", nil),
		},
		Wires: []workflow.Wire{
			{From: "left", Output: "values", To: "match", Input: "left"},
			{From: "right", Output: "values", To: "match", Input: "right"},
			{From: "match", Output: "left", To: "compute", Input: "a"},
			{From: "match", Output: "right", To: "compute", Input: "b"},
			{From: "compute", Output: "values", To: "preview", Input: "values"},
		},
	}
}

func verifyRun(t *testing.T, service *Service, graph workflow.Graph, want []float64) {
	t.Helper()
	result, err := service.Run(context.Background(), graph)
	if err != nil || len(result.Errors) > 0 {
		t.Fatalf("processing failed: %v, %#v", err, result.Errors)
	}
	report := result.Outputs["preview"].(map[string]any)
	samples := report["данные"].([]workflow.Sample)
	values := make([]float64, 0, len(samples))
	for _, sample := range samples {
		values = append(values, sample.Value)
	}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("got %v, want %v", values, want)
	}
}
