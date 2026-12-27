package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

type Engine struct {
	Operations map[string]Operation
}

type schedule struct {
	order []Block
	in    map[string][]Wire
}

func (e Engine) Run(ctx context.Context, graph Graph) (Result, error) {
	plan, err := e.plan(graph)
	if err != nil {
		return Result{}, err
	}
	result := Result{Outputs: map[string]any{}, Errors: map[string]string{}, Warnings: map[string]string{}}
	streams := make(map[string]Streams)
	consumers := make(map[string]int)
	for _, wire := range graph.Wires {
		consumers[wire.From]++
	}
	for _, block := range plan.order {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		input := make(Streams)
		for _, wire := range plan.in[block.ID] {
			values, available := streams[wire.From][wire.Output]
			if !available {
				result.Errors[block.ID] = "Вход «" + wire.Input + "» недоступен из-за ошибки предыдущего блока."
			} else {
				input[wire.Input] = values
			}
			consumers[wire.From]--
			if consumers[wire.From] == 0 {
				delete(streams, wire.From)
			}
		}
		if result.Errors[block.ID] != "" {
			continue
		}
		outcome, err := e.Operations[block.Template.Operation](ctx, block, input)
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err != nil {
			result.Errors[block.ID] = err.Error()
			continue
		}
		if consumers[block.ID] > 0 {
			streams[block.ID] = outcome.Streams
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
	plan := schedule{in: make(map[string][]Wire)}
	if len(graph.Blocks) == 0 {
		return plan, errors.New("добавьте блоки в схему")
	}
	nodes := make(map[string]Block, len(graph.Blocks))
	hasSink := false
	for _, block := range graph.Blocks {
		if block.ID == "" || nodes[block.ID].ID != "" || e.Operations[block.Template.Operation] == nil {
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
		key := [2]string{wire.To, wire.Input}
		if !sourceExists || !targetExists ||
			!slices.Contains(source.Template.Outputs, wire.Output) ||
			!slices.Contains(target.Template.Inputs, wire.Input) || occupied[key] {
			return plan, errors.New("связь содержит неизвестный или уже занятый порт")
		}
		occupied[key] = true
		plan.in[wire.To] = append(plan.in[wire.To], wire)
		next[wire.From] = append(next[wire.From], wire.To)
		indegree[wire.To]++
	}
	for _, block := range graph.Blocks {
		for _, input := range block.Template.Inputs {
			if !occupied[[2]string{block.ID, input}] {
				return plan, fmt.Errorf("блок «%s»: не подключён вход «%s»", block.Template.Title, input)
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
