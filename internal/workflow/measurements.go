package workflow

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"sort"
	"strconv"
)

func Operations() map[string]Operation {
	return map[string]Operation{
		"normalize": normalize, "filter": filter, "match": match,
		"formula": formula,
	}
}

func normalize(_ context.Context, block Block, input Streams) (Outcome, error) {
	factor, err := number(block.Params["factor"], 1)
	if err != nil {
		return Outcome{}, err
	}
	offset, err := number(block.Params["offset"], 0)
	if err != nil {
		return Outcome{}, err
	}
	values := make([]Sample, 0, len(input["values"]))
	for _, sample := range input["values"] {
		sample.Value = sample.Value*factor + offset
		if !finite(sample.Value) {
			return Outcome{}, errors.New("результат нормализации выходит за пределы float64")
		}
		values = append(values, sample)
	}
	return Outcome{Streams: Streams{"values": values}}, nil
}

func filter(_ context.Context, block Block, input Streams) (Outcome, error) {
	minimum, err := number(block.Params["min"], math.Inf(-1))
	if err != nil {
		return Outcome{}, err
	}
	maximum, err := number(block.Params["max"], math.Inf(1))
	if err != nil {
		return Outcome{}, err
	}
	if minimum > maximum {
		return Outcome{}, errors.New("минимум должен быть меньше максимума или равен ему")
	}
	values := make([]Sample, 0, len(input["values"]))
	for _, sample := range input["values"] {
		if sample.Value >= minimum && sample.Value <= maximum {
			values = append(values, sample)
		}
	}
	return Outcome{Streams: Streams{"values": values}}, nil
}

func match(_ context.Context, block Block, input Streams) (Outcome, error) {
	left, right := input["left"], input["right"]
	tolerance, err := number(block.Params["tolerance"], 0)
	if err != nil || tolerance < 0 {
		return Outcome{}, errors.New("допуск должен быть неотрицательным числом")
	}
	if !timeOrdered(left) || !timeOrdered(right) {
		return Outcome{}, errors.New("для сопоставления нужны записи с полем time в порядке возрастания")
	}
	out := Outcome{Streams: Streams{"left": {}, "right": {}}}
	next := 0
	for _, sample := range left {
		at := next + sort.Search(len(right)-next, func(i int) bool {
			return *right[next+i].Time >= *sample.Time
		})
		best := at
		if at > next && (at == len(right) || *sample.Time-*right[at-1].Time <= *right[at].Time-*sample.Time) {
			earlier := *right[at-1].Time
			best = next + sort.Search(at-next, func(i int) bool {
				return *right[next+i].Time >= earlier
			})
		}
		if best < len(right) && math.Abs(*right[best].Time-*sample.Time) <= tolerance {
			out.Streams["left"] = append(out.Streams["left"], sample)
			out.Streams["right"] = append(out.Streams["right"], right[best])
			next = best + 1
		}
	}
	if missed := len(left) + len(right) - 2*len(out.Streams["left"]); missed > 0 {
		out.Warning = fmt.Sprintf("Без пары осталось записей: %d", missed)
	}
	return out, nil
}

func timeOrdered(samples []Sample) bool {
	for i, sample := range samples {
		if sample.Time == nil || (i > 0 && *sample.Time < *samples[i-1].Time) {
			return false
		}
	}
	return true
}

func Preview(_ context.Context, _ Block, input Streams, tables map[string]Table) (Outcome, error) {
	if table, ok := tables["values"]; ok {
		return Outcome{Report: map[string]any{
			"столбцы": table.Columns, "записей": len(table.Rows), "данные": table.Records(50),
		}}, nil
	}
	values := input["values"]
	return Outcome{Report: map[string]any{"записей": len(values), "данные": values[:min(50, len(values))]}}, nil
}

func formula(_ context.Context, block Block, input Streams) (Outcome, error) {
	raw := block.Params["expression"]
	if len(raw) > 1024 {
		return Outcome{}, errors.New("формула слишком длинная")
	}
	expression, err := parser.ParseExpr(raw)
	if err != nil {
		return Outcome{}, errors.New("некорректная формула")
	}
	a, b := input["a"], input["b"]
	if len(a) != len(b) {
		return Outcome{}, errors.New("входы формулы должны содержать одинаковое число записей")
	}
	if _, err := evaluate(expression, 1, 1); err != nil {
		return Outcome{}, err
	}
	values := make([]Sample, 0, len(a))
	for i, sample := range a {
		value, err := evaluate(expression, sample.Value, b[i].Value)
		if err != nil || !finite(value) {
			return Outcome{}, fmt.Errorf("некорректный результат формулы в записи %d", i+1)
		}
		sample.Value = value
		values = append(values, sample)
	}
	return Outcome{Streams: Streams{"values": values}}, nil
}

func evaluate(expression ast.Expr, a, b float64) (float64, error) {
	switch node := expression.(type) {
	case *ast.Ident:
		if node.Name == "a" {
			return a, nil
		}
		if node.Name == "b" {
			return b, nil
		}
	case *ast.BasicLit:
		if node.Kind == token.INT || node.Kind == token.FLOAT {
			return number(node.Value, 0)
		}
	case *ast.ParenExpr:
		return evaluate(node.X, a, b)
	case *ast.UnaryExpr:
		if node.Op == token.ADD || node.Op == token.SUB {
			value, err := evaluate(node.X, a, b)
			if node.Op == token.SUB {
				value = -value
			}
			return value, err
		}
	case *ast.BinaryExpr:
		left, err := evaluate(node.X, a, b)
		if err != nil {
			return 0, err
		}
		right, err := evaluate(node.Y, a, b)
		if err != nil {
			return 0, err
		}
		switch node.Op {
		case token.ADD:
			return left + right, nil
		case token.SUB:
			return left - right, nil
		case token.MUL:
			return left * right, nil
		case token.QUO:
			return left / right, nil
		}
	}
	return 0, errors.New("формула поддерживает a, b, числа, скобки и операции +, -, *, /")
}

func number(raw string, fallback float64) (float64, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || !finite(value) {
		return 0, fmt.Errorf("некорректное число: %q", raw)
	}
	return value, nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
