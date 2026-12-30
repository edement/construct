package fileio

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"instrument-workbench/internal/workflow"
)

const (
	maxFileBytes = 32 << 20
	maxRecords   = 1_000_000
)

func Read(ctx context.Context, block workflow.Block, _ workflow.Streams) (workflow.Outcome, error) {
	path := block.Params["path"]
	if path == "" {
		return workflow.Outcome{}, errors.New("выберите входной файл в настройках блока")
	}
	file, err := os.Open(path)
	if err != nil {
		return workflow.Outcome{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return workflow.Outcome{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return workflow.Outcome{}, errors.New("источник должен быть обычным файлом до 32 МиБ")
	}
	input := io.LimitReader(file, maxFileBytes+1)
	var values []workflow.Sample
	var rejected int
	switch block.Params["format"] {
	case "json", "":
		field := block.Params["field"]
		if field == "" {
			field = "value"
		}
		values, rejected, err = readJSON(ctx, input, field, filepath.Base(path))
	case "bin":
		values, rejected, err = readBIN(ctx, input, filepath.Base(path))
	default:
		err = errors.New("неизвестный формат входного файла")
	}
	if err != nil {
		return workflow.Outcome{}, err
	}
	out := workflow.Outcome{Streams: workflow.Streams{"values": values}}
	if rejected > 0 {
		out.Warning = fmt.Sprintf("Отклонено записей с некорректными полями или значениями: %d", rejected)
	}
	return out, nil
}

func readJSON(ctx context.Context, input io.Reader, field, source string) ([]workflow.Sample, int, error) {
	decoder := json.NewDecoder(input)
	start, err := decoder.Token()
	if err != nil || start != json.Delim('[') {
		return nil, 0, errors.New("ожидается JSON-массив измерений")
	}
	values := make([]workflow.Sample, 0)
	rejected := 0
	for index := 0; decoder.More(); index++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if index == maxRecords {
			return nil, 0, errors.New("файл содержит больше миллиона записей")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, 0, err
		}
		sample, ok := readSample(raw, field, source)
		if ok {
			values = append(values, sample)
		} else {
			rejected++
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, 0, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, 0, errors.New("после массива JSON обнаружены лишние данные")
	}
	return values, rejected, nil
}

func readSample(raw json.RawMessage, field, source string) (workflow.Sample, bool) {
	sample := workflow.Sample{Source: source}
	var value *float64
	if raw[0] == '{' {
		var object map[string]json.RawMessage
		if json.Unmarshal(raw, &object) != nil || json.Unmarshal(object[field], &value) != nil {
			return sample, false
		}
		if t, ok := object["time"]; ok && json.Unmarshal(t, &sample.Time) != nil {
			return sample, false
		}
		if id, ok := object["source"]; ok && json.Unmarshal(id, &sample.Source) != nil {
			return sample, false
		}
	} else if json.Unmarshal(raw, &value) != nil {
		return sample, false
	}
	if value == nil {
		return sample, false
	}
	sample.Value = *value
	return sample, true
}

func readBIN(ctx context.Context, input io.Reader, source string) ([]workflow.Sample, int, error) {
	reader := bufio.NewReader(input)
	values := make([]workflow.Sample, 0)
	rejected := 0
	var record [8]byte
	for index := 0; ; index++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		_, err := io.ReadFull(reader, record[:])
		if errors.Is(err, io.EOF) {
			return values, rejected, nil
		}
		if err != nil {
			return nil, 0, errors.New("BIN-файл заканчивается неполной записью float64")
		}
		if index == maxRecords {
			return nil, 0, errors.New("файл содержит больше миллиона записей")
		}
		value := math.Float64frombits(binary.LittleEndian.Uint64(record[:]))
		if math.IsNaN(value) || math.IsInf(value, 0) {
			rejected++
			continue
		}
		values = append(values, workflow.Sample{Value: value, Source: source})
	}
}

func Export(ctx context.Context, block workflow.Block, input workflow.Streams, tables map[string]workflow.Table) (workflow.Outcome, error) {
	path := block.Params["path"]
	if path == "" {
		return workflow.Outcome{}, errors.New("выберите выходной файл в настройках блока")
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".workbench-export-*")
	if err != nil {
		return workflow.Outcome{}, err
	}
	defer os.Remove(file.Name())
	values := input["values"]
	count := len(values)
	if table, ok := tables["values"]; ok {
		count = len(table.Rows)
		err = writeTable(ctx, file, table)
	} else {
		err = json.NewEncoder(file).Encode(values)
	}
	closeErr := file.Close()
	if err := errors.Join(err, closeErr, ctx.Err()); err != nil {
		return workflow.Outcome{}, err
	}
	if block.Params["overwrite"] == "true" {
		err = os.Rename(file.Name(), path)
	} else {
		err = os.Link(file.Name(), path)
	}
	if errors.Is(err, os.ErrExist) {
		return workflow.Outcome{}, errors.New("файл уже существует. Выберите другой путь или разрешите перезапись в настройках экспорта.")
	}
	if err != nil {
		return workflow.Outcome{}, err
	}
	return workflow.Outcome{Report: map[string]any{"файл": path, "записей": count}}, nil
}

func writeTable(ctx context.Context, writer io.Writer, table workflow.Table) error {
	output := bufio.NewWriter(writer)
	if err := output.WriteByte('['); err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	for i := range table.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i > 0 {
			if err := output.WriteByte(','); err != nil {
				return err
			}
		}
		if err := encoder.Encode(table.Record(i)); err != nil {
			return err
		}
	}
	if _, err := output.WriteString("]\n"); err != nil {
		return err
	}
	return output.Flush()
}
