package desktop

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"instrument-workbench/internal/catalog"
	"instrument-workbench/internal/csvsource"
	"instrument-workbench/internal/pythonblock"
	"instrument-workbench/internal/workflow"
)

func TestTelemetryCSVOutputs(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, pythonblock.Runner{})
	ctx := context.Background()
	const path = "../../examples/telemetry.csv"
	preview, err := svc.InspectCSV(ctx, path, "{}")
	if err != nil || len(preview.Headers) != 15 || len(preview.Rows) != 5 || preview.Rows[0]["rx"] != 6878.137 {
		t.Fatalf("telemetry preview: %#v, %v", preview, err)
	}
	outputs := []csvsource.Output{
		{ID: "position", Name: "Положение", Fields: []string{"t", "rx", "ry", "rz"}},
		{ID: "sun", Name: "Солнце", Fields: []string{"sx", "sy", "sz"}},
	}
	resultPath := filepath.Join(dir, "sun.json")
	graph := workflow.Graph{
		Blocks: []workflow.Block{
			csvBlock(t, path, csvsource.Profile{}, outputs),
			demoBlock("column", "column", map[string]string{"field": "rx", "time": "t"}),
			demoBlock("preview", "preview", nil),
			demoBlock("export", "export", map[string]string{"path": resultPath}),
		},
		Wires: []workflow.Wire{
			{From: "csv", Output: "position", To: "column", Input: "table"},
			{From: "column", Output: "values", To: "preview", Input: "values"},
			{From: "csv", Output: "sun", To: "export", Input: "values"},
		},
	}
	out, err := svc.Run(ctx, graph)
	if err != nil || len(out.Errors) != 0 {
		t.Fatalf("telemetry pipeline: %#v, %v", out, err)
	}
	report := out.Outputs["preview"].(map[string]any)
	samples := report["данные"].([]workflow.Sample)
	if report["записей"] != 1801 || samples[0].Value != 6878.137 || samples[1].Time == nil || *samples[1].Time != 10 {
		t.Fatalf("bad extracted range: %#v", report)
	}
	raw, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var records []map[string]float64
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 1801 || len(records[0]) != 3 || math.Abs(records[0]["sx"]-.965925826289) > 1e-12 {
		t.Fatalf("incorrect exported table: %d rows", len(records))
	}
}

func TestCSVProfilesAndPartialBranches(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, pythonblock.Runner{})
	ctx := context.Background()
	profile := csvsource.Profile{Name: "Лаборатория", Mapping: map[string]string{"rx": "Axis A", "memo": "note"}}
	if err := svc.SaveCSVProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	profiles, err := svc.CSVProfiles(ctx)
	var saved csvsource.Profile
	if err != nil || len(profiles) != 1 || json.Unmarshal(profiles[0], &saved) != nil || saved.Mapping["rx"] != "Axis A" {
		t.Fatalf("profiles were not saved: %#v, %v", profiles, err)
	}
	path := filepath.Join(dir, "partial.csv")
	if err := os.WriteFile(path, []byte("\ufeffradily;time;\"Axis A\";radialz;note\n2;10;1;3;\"a;b\"\n5;20;4;6;\n9;30\n"), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := svc.InspectCSV(ctx, path, string(profiles[0]))
	if err != nil || preview.Delimiter != ";" || len(preview.Rows) != 2 || preview.Warning == "" ||
		preview.Rows[0]["rx"] != float64(1) || preview.Rows[0]["memo"] != "a;b" {
		t.Fatalf("partial preview: %#v, %v", preview, err)
	}
	graph := workflow.Graph{
		Blocks: []workflow.Block{
			csvBlock(t, path, saved, []csvsource.Output{
				{ID: "available", Name: "Есть", Fields: []string{"t", "rx", "ry", "rz", "memo"}},
				{ID: "missing", Name: "Нет", Fields: []string{"wx"}},
			}),
			demoBlock("ok", "preview", nil), demoBlock("bad", "preview", nil),
		},
		Wires: []workflow.Wire{
			{From: "csv", Output: "available", To: "ok", Input: "values"},
			{From: "csv", Output: "missing", To: "bad", Input: "values"},
		},
	}
	out, err := svc.Run(ctx, graph)
	if err != nil || out.Errors["ok"] != "" || !strings.Contains(out.Errors["bad"], "wx") || out.Warnings["csv"] == "" {
		t.Fatalf("branches did not remain independent: %#v, %v", out, err)
	}
	table := out.Outputs["ok"].(map[string]any)["данные"].([]map[string]any)
	if len(table) != 2 || table[1]["memo"] != nil || table[1]["t"] != float64(20) {
		t.Fatalf("unexpected values: %#v", table)
	}
	graph.Blocks[1] = demoBlock("ok", "filter", nil)
	if _, err := svc.Run(ctx, graph); err == nil || !strings.Contains(err.Error(), "несовместимые типы") {
		t.Fatalf("table connected to scalar input: %v", err)
	}
}

func TestCSVAmbiguousHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ambiguous.csv")
	if err := os.WriteFile(path, []byte("t,time,radialx\n2,10,3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	preview, err := csvsource.Inspect(ctx, path, csvsource.Profile{})
	if err != nil {
		t.Fatal(err)
	}
	var candidates []string
	for _, field := range preview.Fields {
		if field.Name == "t" {
			candidates = field.Candidates
		}
	}
	if len(candidates) != 2 {
		t.Fatalf("expected ambiguity: %#v", preview)
	}
	preview, err = csvsource.Inspect(ctx, path, csvsource.Profile{Mapping: map[string]string{"t": "time"}})
	if err != nil || preview.Rows[0]["t"] != float64(10) {
		t.Fatalf("manual mapping failed: %#v, %v", preview, err)
	}
}

func TestCSVFeedsPythonTable(t *testing.T) {
	executable := os.Getenv("WORKBENCH_TEST_PYTHON")
	if executable == "" {
		t.Skip("WORKBENCH_TEST_PYTHON is not configured")
	}
	dir := t.TempDir()
	store, err := catalog.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, pythonblock.Runner{Executable: executable, TempDir: dir})
	ctx := context.Background()
	template := workflow.Template{
		ID: "read_table", Version: 1, Title: "Таблица Python", Operation: "python",
		Inputs: []string{"table"}, Outputs: []string{"values"},
		Code: "def run(inputs, params): return {'values': [row['rx'] for row in inputs['table']]}",
	}
	if err := svc.SaveTemplate(ctx, template); err != nil {
		t.Fatal(err)
	}
	graph := workflow.Graph{
		Blocks: []workflow.Block{
			csvBlock(t, "../../examples/telemetry.csv", csvsource.Profile{}, []csvsource.Output{
				{ID: "position", Name: "Положение", Fields: []string{"t", "rx"}},
			}),
			demoBlock("python", template.ID, nil),
			demoBlock("preview", "preview", nil),
		},
		Wires: []workflow.Wire{
			{From: "csv", Output: "position", To: "python", Input: "table"},
			{From: "python", Output: "values", To: "preview", Input: "values"},
		},
	}
	out, err := svc.Run(ctx, graph)
	if err != nil || len(out.Errors) > 0 {
		t.Fatalf("CSV to Python failed: %#v, %v", out, err)
	}
	report := out.Outputs["preview"].(map[string]any)
	samples := report["данные"].([]workflow.Sample)
	if report["записей"] != 1801 || samples[0].Value != 6878.137 {
		t.Fatalf("unexpected values: %#v", report)
	}
}

func demoBlock(id, template string, params map[string]string) workflow.Block {
	return workflow.Block{ID: id, Template: workflow.Template{ID: template, Version: 1}, Params: params}
}

func csvBlock(t *testing.T, path string, profile csvsource.Profile, outputs []csvsource.Output) workflow.Block {
	t.Helper()
	encodedProfile, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	encodedOutputs, err := json.Marshal(outputs)
	if err != nil {
		t.Fatal(err)
	}
	return demoBlock("csv", "csv", map[string]string{"path": path, "profile": string(encodedProfile), "outputs": string(encodedOutputs)})
}
