package pythonblock

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"instrument-workbench/internal/workflow"
)

func decodeOutputs(raw []byte, outputs []string) (workflow.Outcome, error) {
	var ports map[string][]any
	if err := json.Unmarshal(raw, &ports); err != nil {
		return workflow.Outcome{}, fmt.Errorf("каждый выход Python должен содержать массив: %w", err)
	}
	result := workflow.Outcome{Streams: make(workflow.Streams), Tables: make(map[string]workflow.Table)}
	for _, name := range outputs {
		values := ports[name]
		if values == nil {
			return workflow.Outcome{}, fmt.Errorf("выход «%s» должен содержать массив чисел или записей", name)
		}
		if len(values) > 0 {
			if first, ok := values[0].(map[string]any); ok {
				table, err := decodeTable(first, values)
				if err != nil {
					return workflow.Outcome{}, fmt.Errorf("выход «%s»: %w", name, err)
				}
				result.Tables[name] = table
				continue
			}
		}
		samples := make([]workflow.Sample, 0, len(values))
		for i, item := range values {
			value, ok := item.(float64)
			if !ok {
				return workflow.Outcome{}, fmt.Errorf("выход «%s», элемент %d: ожидается число. Не смешивайте числа и записи в одном массиве", name, i+1)
			}
			samples = append(samples, workflow.Sample{Value: value})
		}
		result.Streams[name] = samples
	}
	return result, nil
}

func decodeTable(first map[string]any, records []any) (workflow.Table, error) {
	columns := slices.Sorted(maps.Keys(first))
	if len(columns) == 0 || slices.ContainsFunc(columns, func(name string) bool { return strings.TrimSpace(name) == "" }) {
		return workflow.Table{}, errors.New("у таблицы должны быть именованные столбцы")
	}
	if len(columns) > 256 || len(records) > 4_000_000/len(columns) {
		return workflow.Table{}, errors.New("таблица превышает лимит столбцов или ячеек")
	}
	table := workflow.Table{Columns: columns, Rows: make([][]any, 0, len(records))}
	for index, item := range records {
		record, ok := item.(map[string]any)
		if !ok || len(record) != len(columns) {
			return workflow.Table{}, fmt.Errorf("строка %d должна содержать те же столбцы, что и первая строка", index+1)
		}
		row := make([]any, len(columns))
		for col, name := range columns {
			cell, exists := record[name]
			if !exists {
				return workflow.Table{}, fmt.Errorf("в строке %d отсутствует столбец «%s»", index+1, name)
			}
			switch cell.(type) {
			case nil, float64, string, bool:
				row[col] = cell
			default:
				return workflow.Table{}, fmt.Errorf("строка %d, столбец «%s»: допустимы число, строка, логическое значение или null", index+1, name)
			}
		}
		table.Rows = append(table.Rows, row)
	}
	return table, nil
}
