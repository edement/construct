package csvsource

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"instrument-workbench/internal/workflow"
)

const (
	maxBytes = 32 << 20
	maxRows  = 1_000_000
	maxCells = 4_000_000
)

type Preview struct {
	Headers   []string         `json:"headers"`
	Fields    []Field          `json:"fields"`
	Rows      []map[string]any `json:"rows"`
	Delimiter string           `json:"delimiter"`
	Warning   string           `json:"warning,omitempty"`
}

type source struct {
	*csv.Reader
	headers []string
}

func open(path string, profile Profile) (*os.File, source, error) {
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		return nil, source{}, errors.New("выберите файл с расширением .csv")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, source{}, err
	}
	info, err := file.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() > maxBytes) {
		err = errors.New("CSV должен быть обычным файлом до 32 МиБ")
	}
	delimiter := ','
	if err == nil {
		if profile.Delimiter == "" {
			delimiter, err = detect(file)
		} else {
			delimiter = rune(profile.Delimiter[0])
		}
	}
	if err == nil {
		err = seekData(file)
	}
	if err != nil {
		file.Close()
		return nil, source{}, err
	}
	reader := csv.NewReader(io.LimitReader(file, maxBytes+1))
	reader.Comma = delimiter
	headers, err := reader.Read()
	if err != nil {
		file.Close()
		return nil, source{}, fmt.Errorf("не удалось прочитать заголовки CSV: %w", err)
	}
	if len(headers) > 256 {
		file.Close()
		return nil, source{}, errors.New("в CSV допускается до 256 столбцов")
	}
	for index, header := range headers {
		if !utf8.ValidString(header) {
			file.Close()
			return nil, source{}, errors.New("сохраните CSV в кодировке UTF-8")
		}
		headers[index] = strings.TrimSpace(header)
		if headers[index] == "" {
			headers[index] = fmt.Sprintf("column_%d", index+1)
		}
	}
	return file, source{reader, headers}, nil
}

func seekData(file *os.File) error {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	var bom [3]byte
	n, err := io.ReadFull(file, bom[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	if n == 3 && string(bom[:]) == "\xef\xbb\xbf" {
		return nil
	}
	_, err = file.Seek(0, io.SeekStart)
	return err
}

func detect(file *os.File) (rune, error) {
	best, score := ',', -1
	for _, separator := range []rune{',', ';', '\t'} {
		if err := seekData(file); err != nil {
			return best, err
		}
		reader := csv.NewReader(io.LimitReader(file, maxBytes+1))
		reader.Comma = separator
		headers, err := reader.Read()
		if err != nil {
			continue
		}
		current := len(headers) * 2
		for range 4 {
			_, err := reader.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err == nil {
				current++
			} else {
				current -= 2
			}
		}
		if current > score {
			best, score = separator, current
		}
	}
	return best, nil
}

func cell(raw string) any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if value, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) {
		return value
	}
	return raw
}

func (s source) readRow() ([]any, error) {
	record, err := s.Read()
	if err != nil {
		return nil, err
	}
	values := make([]any, len(record))
	for i, raw := range record {
		if !utf8.ValidString(raw) {
			return nil, fmt.Errorf("файл содержит текст вне кодировки UTF-8")
		}
		values[i] = cell(raw)
	}
	return values, nil
}

func Inspect(ctx context.Context, path string, profile Profile) (Preview, error) {
	file, input, err := open(path, profile)
	if err != nil {
		return Preview{}, err
	}
	defer file.Close()
	fields := resolve(input.headers, profile)
	out := Preview{Headers: input.headers, Fields: fields, Rows: []map[string]any{}, Delimiter: string(input.Comma)}
	for attempt := 0; attempt < 20 && len(out.Rows) < 5; attempt++ {
		if err := ctx.Err(); err != nil {
			return Preview{}, err
		}
		values, err := input.readRow()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, csv.ErrFieldCount) {
			out.Warning = "В начале CSV есть строки с неверным числом ячеек. Они будут пропущены при запуске."
			continue
		}
		if err != nil {
			return Preview{}, err
		}
		row := make(map[string]any)
		for _, field := range fields {
			if field.index >= 0 {
				row[field.Name] = values[field.index]
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

func Read(ctx context.Context, block workflow.Block, _ workflow.Streams, _ map[string]workflow.Table) (workflow.Outcome, error) {
	profile, err := ParseProfile(block.Params["profile"])
	if err != nil {
		return workflow.Outcome{}, err
	}
	outputs, err := ParseOutputs(block.Params["outputs"])
	if err != nil {
		return workflow.Outcome{}, err
	}
	file, input, err := open(block.Params["path"], profile)
	if err != nil {
		return workflow.Outcome{}, err
	}
	defer file.Close()
	fields := resolve(input.headers, profile)
	available := make(map[string]Field)
	var all, ambiguous []string
	for _, field := range fields {
		if field.index >= 0 {
			all = append(all, field.Name)
		} else if len(field.Candidates) > 0 {
			ambiguous = append(ambiguous, field.Name)
		}
		available[field.Name] = field
	}
	out := workflow.Outcome{Tables: map[string]workflow.Table{}, PortErrors: map[string]string{}}
	indices := make(map[string][]int)
	columns := 0
	for _, port := range outputs {
		names := port.Fields
		if port.All {
			names = all
		}
		var missing, unclear []string
		if port.All {
			unclear = append(unclear, ambiguous...)
		}
		var selected []int
		for _, name := range names {
			field, ok := available[name]
			switch {
			case ok && field.index >= 0:
				selected = append(selected, field.index)
			case len(field.Candidates) > 0:
				unclear = append(unclear, name)
			default:
				missing = append(missing, name)
			}
		}
		var issues []string
		if len(missing) > 0 {
			issues = append(issues, "нет полей "+strings.Join(missing, ", "))
		}
		if len(unclear) > 0 {
			issues = append(issues, "уточните соответствие полей "+strings.Join(unclear, ", "))
		}
		if len(selected) == 0 && len(issues) == 0 {
			issues = append(issues, "нет доступных столбцов")
		}
		if len(issues) > 0 {
			out.PortErrors[port.ID] = fmt.Sprintf("выход «%s»: %s", port.Name, strings.Join(issues, "; "))
			continue
		}
		indices[port.ID] = selected
		columns += len(selected)
		out.Tables[port.ID] = workflow.Table{Columns: names, Rows: [][]any{}, Source: filepath.Base(block.Params["path"])}
	}
	rejected, firstBadLine := 0, 0
	for row := 0; columns > 0; row++ {
		if err := ctx.Err(); err != nil {
			return workflow.Outcome{}, err
		}
		values, err := input.readRow()
		if errors.Is(err, io.EOF) {
			break
		}
		if row >= maxRows || (row+1)*columns > maxCells {
			return workflow.Outcome{}, errors.New("CSV превышает лимит строк или ячеек. Сократите файл или число выходов.")
		}
		if errors.Is(err, csv.ErrFieldCount) {
			rejected++
			if firstBadLine == 0 {
				var parse *csv.ParseError
				if errors.As(err, &parse) {
					firstBadLine = parse.Line
				}
			}
			continue
		}
		if err != nil {
			return workflow.Outcome{}, err
		}
		for id, selected := range indices {
			table := out.Tables[id]
			row := make([]any, len(selected))
			for i, position := range selected {
				row[i] = values[position]
			}
			table.Rows = append(table.Rows, row)
			out.Tables[id] = table
		}
	}
	if rejected > 0 {
		out.Warning = fmt.Sprintf("Пропущено строк с неверным числом ячеек: %d. Первая строка: %d.", rejected, firstBadLine)
	}
	return out, nil
}

func Column(_ context.Context, block workflow.Block, _ workflow.Streams, tables map[string]workflow.Table) (workflow.Outcome, error) {
	table := tables["table"]
	index := slices.Index(table.Columns, block.Params["field"])
	if index < 0 {
		return workflow.Outcome{}, fmt.Errorf("в таблице нет столбца «%s»", block.Params["field"])
	}
	time := slices.Index(table.Columns, block.Params["time"])
	if time < 0 && block.Params["time"] != "" {
		return workflow.Outcome{}, fmt.Errorf("в таблице нет столбца времени «%s»", block.Params["time"])
	}
	stream := make([]workflow.Sample, 0, len(table.Rows))
	for _, row := range table.Rows {
		value, ok := row[index].(float64)
		if !ok {
			continue
		}
		sample := workflow.Sample{Value: value, Source: table.Source}
		if time >= 0 {
			stamp, ok := row[time].(float64)
			if !ok {
				continue
			}
			sample.Time = &stamp
		}
		stream = append(stream, sample)
	}
	out := workflow.Outcome{Streams: workflow.Streams{"values": stream}}
	if missed := len(table.Rows) - len(stream); missed > 0 {
		out.Warning = fmt.Sprintf("Пропущено строк без числовых значений: %d", missed)
	}
	return out, nil
}
