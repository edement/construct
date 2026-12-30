package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

type Engine struct {
	Operations      map[string]Operation
	TableOperations map[string]TableOperation
}

type schedule struct {
	order        []Block
	in           map[string][]Wire
	pythonInputs map[string][]string
}

func (e Engine) Run(ctx context.Context, graph Graph) (Result, error) {
	plan, err := e.plan(graph)
	if err != nil {
		return Result{}, err
	}
	result := Result{Outputs: map[string]any{}, Errors: map[string]string{}, Warnings: map[string]string{}}
	streams := make(map[string]Outcome)
	consumers := make(map[string]int)
	for _, wire := range graph.Wires {
		consumers[wire.From]++
	}
	for _, block := range plan.order {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		input := make(Streams)
		tables := make(map[string]Table)
		for _, wire := range plan.in[block.ID] {
			key := wire.Input
			source := streams[wire.From]
			values, available := source.Streams[wire.Output]
			table, tableAvailable := source.Tables[wire.Output]
			if (tableAvailable || available) && !acceptsInput(block.Template.Operation, tableAvailable) {
				wanted := "числовой ряд"
				if block.Template.Operation == "column" {
					wanted = "таблица"
				}
				result.Errors[block.ID] = fmt.Sprintf("вход «%s»: ожидается %s", key, wanted)
			} else if tableAvailable {
				tables[key] = table
			} else if !available {
				if issue := source.PortErrors[wire.Output]; issue != "" {
					result.Errors[block.ID] = "Вход «" + key + "»: " + issue
				} else {
					result.Errors[block.ID] = "Вход «" + key + "» недоступен из-за ошибки предыдущего блока."
				}
			} else {
				input[key] = values
			}
			consumers[wire.From]--
			if consumers[wire.From] == 0 {
				delete(streams, wire.From)
			}
		}
		if result.Errors[block.ID] != "" {
			continue
		}
		if block.Template.Operation == "python" {
			block.Template.Inputs = plan.pythonInputs[block.ID]
		}
		var outcome Outcome
		var err error
		if operation := e.TableOperations[block.Template.Operation]; operation != nil {
			outcome, err = operation(ctx, block, input, tables)
		} else {
			outcome, err = e.Operations[block.Template.Operation](ctx, block, input)
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err != nil {
			result.Errors[block.ID] = err.Error()
			continue
		}
		if consumers[block.ID] > 0 {
			streams[block.ID] = outcome
		}
		if outcome.Report != nil {
			result.Outputs[block.ID] = outcome.Report
		}
		if outcome.Warning != "" {
			result.Warnings[block.ID] = outcome.Warning
		}
	}
	return result, nil
}

func (e Engine) plan(graph Graph) (schedule, error) {
	plan := schedule{in: make(map[string][]Wire), pythonInputs: make(map[string][]string)}
	if len(graph.Blocks) == 0 {
		return plan, errors.New("добавьте блоки в схему")
	}
	nodes := make(map[string]Block, len(graph.Blocks))
	hasSink := false
	for _, block := range graph.Blocks {
		if block.ID == "" || nodes[block.ID].ID != "" ||
			(e.Operations[block.Template.Operation] == nil && e.TableOperations[block.Template.Operation] == nil) {
			return plan, fmt.Errorf("некорректный экземпляр блока «%s»", block.Template.Title)
		}
		nodes[block.ID] = block
		hasSink = hasSink || len(block.Template.Outputs) == 0
	}
	if !hasSink {
		return plan, errors.New("добавьте конечный блок предпросмотра или экспорта")
	}
	next := make(map[string][]string)
	indegree := make(map[string]int)
	occupied := make(map[[2]string]bool)
	for _, wire := range graph.Wires {
		source, sourceExists := nodes[wire.From]
		target, targetExists := nodes[wire.To]
		python := target.Template.Operation == "python"
		if python && wire.LegacyInputAlias != "" {
			wire.Input = wire.LegacyInputAlias
		}
		key := [2]string{wire.To, wire.Input}
		if !sourceExists || !targetExists ||
			!slices.Contains(source.Template.Outputs, wire.Output) ||
			(!python && !slices.Contains(target.Template.Inputs, wire.Input)) || occupied[key] {
			return plan, errors.New("связь содержит неизвестный или уже занятый порт")
		}
		if source.Template.Operation != "python" && !acceptsInput(target.Template.Operation, source.Template.Operation == "csv") {
			return plan, fmt.Errorf("несовместимые типы портов блоков «%s» и «%s»", source.Template.Title, target.Template.Title)
		}
		occupied[key] = true
		plan.in[wire.To] = append(plan.in[wire.To], wire)
		next[wire.From] = append(next[wire.From], wire.To)
		indegree[wire.To]++
	}
	for _, block := range graph.Blocks {
		if block.Template.Operation == "python" {
			names := make([]string, 0, len(plan.in[block.ID]))
			for _, wire := range plan.in[block.ID] {
				names = append(names, wire.Input)
			}
			if err := ValidatePythonInputs(names); err != nil {
				return plan, fmt.Errorf("блок «%s»: %w", block.Template.Title, err)
			}
			plan.pythonInputs[block.ID] = names
		} else {
			for _, input := range block.Template.Inputs {
				if !occupied[[2]string{block.ID, input}] {
					return plan, fmt.Errorf("блок «%s»: не подключён вход «%s»", block.Template.Title, input)
				}
			}
		}
		if indegree[block.ID] == 0 {
			plan.order = append(plan.order, block)
		}
	}
	for i := 0; i < len(plan.order); i++ {
		for _, id := range next[plan.order[i].ID] {
			indegree[id]--
			if indegree[id] == 0 {
				plan.order = append(plan.order, nodes[id])
			}
		}
	}
	if len(plan.order) != len(graph.Blocks) {
		return plan, errors.New("схема содержит цикл")
	}
	return plan, nil
}

func acceptsInput(operation string, table bool) bool {
	if !table {
		return operation != "column"
	}
	return operation == "preview" || operation == "export" || operation == "python" || operation == "column"
}
