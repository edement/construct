package workflow

import "context"

type Template struct {
	ID        string            `json:"id"`
	Version   int               `json:"version"`
	Title     string            `json:"title"`
	Operation string            `json:"operation"`
	Inputs    []string          `json:"inputs"`
	Outputs   []string          `json:"outputs"`
	Defaults  map[string]string `json:"defaults"`
	Code      string            `json:"code,omitempty"`
}

type Block struct {
	ID       string            `json:"id"`
	Template Template          `json:"template"`
	Params   map[string]string `json:"params"`
}

type Wire struct {
	From             string `json:"from"`
	Output           string `json:"output"`
	To               string `json:"to"`
	Input            string `json:"input"`
	LegacyInputAlias string `json:"inputAlias,omitempty"`
}

type Graph struct {
	Blocks []Block `json:"blocks"`
	Wires  []Wire  `json:"wires"`
}

type Sample struct {
	Value  float64  `json:"value"`
	Time   *float64 `json:"time,omitempty"`
	Source string   `json:"source,omitempty"`
}

type Streams map[string][]Sample

type Table struct {
	Columns []string
	Rows    [][]any
	Source  string
}

func (t Table) Record(index int) map[string]any {
	record := make(map[string]any, len(t.Columns))
	for column, name := range t.Columns {
		record[name] = t.Rows[index][column]
	}
	return record
}

func (t Table) Records(limit int) []map[string]any {
	records := make([]map[string]any, min(limit, len(t.Rows)))
	for i := range records {
		records[i] = t.Record(i)
	}
	return records
}

type Outcome struct {
	Streams    Streams
	Tables     map[string]Table
	PortErrors map[string]string
	Report     any
	Warning    string
}

type Operation func(context.Context, Block, Streams) (Outcome, error)
type TableOperation func(context.Context, Block, Streams, map[string]Table) (Outcome, error)

type Result struct {
	Outputs  map[string]any    `json:"outputs"`
	Errors   map[string]string `json:"errors"`
	Warnings map[string]string `json:"warnings"`
}
