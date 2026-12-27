package workflow

import (
	"errors"
	"regexp"
	"strings"
)

func Builtins() []Template {
	return []Template{
		{ID: "file", Version: 1, Title: "Источник из файла", Operation: "file", Inputs: []string{}, Outputs: []string{"values"}, Defaults: map[string]string{"path": "", "format": "json", "field": ""}},
		{ID: "normalize", Version: 1, Title: "Нормализация", Operation: "normalize", Inputs: []string{"values"}, Outputs: []string{"values"}, Defaults: map[string]string{"factor": "1", "offset": "0"}},
		{ID: "filter", Version: 1, Title: "Фильтр", Operation: "filter", Inputs: []string{"values"}, Outputs: []string{"values"}, Defaults: map[string]string{"min": "", "max": ""}},
		{ID: "match", Version: 1, Title: "Сопоставление", Operation: "match", Inputs: []string{"left", "right"}, Outputs: []string{"left", "right"}, Defaults: map[string]string{"tolerance": "0"}},
		{ID: "formula", Version: 1, Title: "Формула", Operation: "formula", Inputs: []string{"a", "b"}, Outputs: []string{"values"}, Defaults: map[string]string{"expression": "(a + b) / 2"}},
		{ID: "preview", Version: 1, Title: "Предпросмотр", Operation: "preview", Inputs: []string{"values"}, Outputs: []string{}, Defaults: map[string]string{}},
		{ID: "export", Version: 1, Title: "Экспорт JSON", Operation: "export", Inputs: []string{"values"}, Outputs: []string{}, Defaults: map[string]string{"path": "", "overwrite": "false"}},
	}
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func ValidatePython(template Template) error {
	if template.Operation != "python" || template.ID == "" || template.Version < 1 ||
		strings.TrimSpace(template.Title) == "" || strings.TrimSpace(template.Code) == "" ||
		len(template.Code) > 256<<10 || len(template.Outputs) == 0 {
		return errors.New("укажите название, хотя бы один выход и код Python до 256 КиБ")
	}
	for _, list := range [][]string{template.Inputs, template.Outputs} {
		seen := make(map[string]bool)
		for _, name := range list {
			if seen[name] || !identifier.MatchString(name) {
				return errors.New("названия портов должны быть уникальными идентификаторами")
			}
			seen[name] = true
		}
	}
	return nil
}
