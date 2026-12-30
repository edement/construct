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

func TestPythonAltitudeTable(t *testing.T) {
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
		ID: "altitude", Version: 1, Title: "Расчёт длины вектора", Operation: "python",
		Inputs: []string{}, Outputs: []string{"altitude"},
		Code: "from math import hypot\n\ndef run(inputs, params):\n" +
			"    assert len(inputs['Altitude']) == len(inputs['poop'])\n" +
			"    rows = []\n    for row in inputs['Altitude']:\n" +
			"        rows.append({'altitude': hypot(row['rx'], row['ry'], row['rz']), 't': row['t']})\n" +
			"    return {'altitude': rows}\n",
	}
	if err := svc.SaveTemplate(ctx, template); err != nil {
		t.Fatal(err)
	}
	test, err := svc.TestPython(ctx, template, `{"Altitude":[{"t":12,"rx":3,"ry":4,"rz":0}],"poop":[{"t":12}]}`)
	var testData map[string][]map[string]float64
	if err != nil || json.Unmarshal([]byte(test), &testData) != nil ||
		len(testData["altitude"]) != 1 || testData["altitude"][0]["altitude"] != 5 || testData["altitude"][0]["t"] != 12 {
		t.Fatalf("Python test did not preserve the table: %s (%v)", test, err)
	}
	resultPath := filepath.Join(dir, "altitude.json")
	graph := workflow.Graph{
		Blocks: []workflow.Block{
			csvBlock(t, "../../examples/telemetry.csv", csvsource.Profile{}, []csvsource.Output{
				{ID: "position", Name: "Altitude", Fields: []string{"t", "rx", "ry", "rz"}},
				{ID: "other", Name: "poop", Fields: []string{"t"}},
			}),
			demoBlock("python", template.ID, nil),
			demoBlock("preview", "preview", nil),
			demoBlock("export", "export", map[string]string{"path": resultPath}),
			demoBlock("filter", "filter", nil),
		},
		Wires: []workflow.Wire{
			{From: "csv", Output: "position", To: "python", Input: "Altitude"},
			{From: "csv", Output: "other", To: "python", Input: "poop"},
			{From: "python", Output: "altitude", To: "preview", Input: "values"},
			{From: "python", Output: "altitude", To: "export", Input: "values"},
			{From: "python", Output: "altitude", To: "filter", Input: "values"},
		},
	}
	document, err := json.Marshal(struct {
		catalog.ProjectTitle
		workflow.Graph
	}{catalog.ProjectTitle{ID: "table", Title: "Имена входов"}, graph})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveProject(ctx, document); err != nil {
		t.Fatal(err)
	}
	saved, err := svc.OpenProject(ctx, "table")
	if err != nil {
		t.Fatal(err)
	}
	graph = workflow.Graph{}
	if err := json.Unmarshal(saved, &graph); err != nil || len(graph.Wires) < 2 ||
		graph.Wires[0].Input != "Altitude" || graph.Wires[1].Input != "poop" {
		t.Fatalf("Python input names were not saved: %#v, %v", graph.Wires, err)
	}
	out, err := svc.Run(ctx, graph)
	if err != nil || len(out.Errors) != 1 || !strings.Contains(out.Errors["filter"], "числовой ряд") {
		t.Fatalf("Python table pipeline: %#v, %v", out, err)
	}
	preview := out.Outputs["preview"].(map[string]any)
	rows := preview["данные"].([]map[string]any)
	if preview["записей"] != 1801 || rows[0]["t"] != float64(0) || rows[0]["altitude"] != 6878.137 ||
		rows[1]["t"] != float64(10) || math.Abs(rows[1]["altitude"].(float64)-math.Hypot(math.Hypot(6877.715728865, 47.284581306), 59.658294175)) > 1e-9 {
		t.Fatalf("unexpected preview: %#v", rows[:2])
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var exported []map[string]float64
	if err := json.Unmarshal(data, &exported); err != nil || len(exported) != 1801 ||
		exported[1800]["t"] != 18000 || len(exported[0]) != 2 {
		t.Fatalf("unexpected export: %d rows, %v", len(exported), err)
	}
}
