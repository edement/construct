package csvsource

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type Profile struct {
	Name      string              `json:"name"`
	Delimiter string              `json:"delimiter"`
	Aliases   map[string][]string `json:"aliases"`
	Mapping   map[string]string   `json:"mapping"`
}

type Output struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
	All    bool     `json:"all"`
}

type Field struct {
	Name       string   `json:"name"`
	Header     string   `json:"header,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	index      int
}

var defaultAliases = map[string][]string{
	"t":  {"time", "timestamp"},
	"rx": {"radialx"}, "ry": {"radialy", "radily"}, "rz": {"radialz", "radilz"},
	"sx": {"sunx"}, "sy": {"suny"}, "sz": {"sunz"},
	"qx": {"quaternionx"}, "qy": {"quaterniony"}, "qz": {"quaternionz"}, "qw": {"quaternionw"},
	"wx": {"angularvelocityx"}, "wy": {"angularvelocityy"}, "wz": {"angularvelocityz"},
	"eclipse": {},
}

var outputID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func ParseProfile(raw string) (Profile, error) {
	var profile Profile
	if err := json.Unmarshal([]byte(raw), &profile); err != nil {
		return profile, errors.New("повреждены настройки профиля CSV")
	}
	if profile.Delimiter != "" && profile.Delimiter != "," && profile.Delimiter != ";" && profile.Delimiter != "\t" {
		return profile, errors.New("допустимые разделители CSV: запятая, точка с запятой и табуляция")
	}
	return profile, nil
}

func ParseOutputs(raw string) ([]Output, error) {
	var outputs []Output
	if err := json.Unmarshal([]byte(raw), &outputs); err != nil || len(outputs) == 0 || len(outputs) > 32 {
		return nil, errors.New("настройте от 1 до 32 выходов CSV")
	}
	ids, names := make(map[string]bool), make(map[string]bool)
	for _, out := range outputs {
		name := strings.ToLower(strings.TrimSpace(out.Name))
		if !outputID.MatchString(out.ID) || ids[out.ID] || name == "" || names[name] || (!out.All && len(out.Fields) == 0) {
			return nil, errors.New("у каждого выхода CSV должны быть уникальное имя и выбранные столбцы")
		}
		ids[out.ID], names[name] = true, true
		fields := make(map[string]bool)
		for _, field := range out.Fields {
			if strings.TrimSpace(field) == "" || fields[field] {
				return nil, fmt.Errorf("повторяющийся или пустой столбец на выходе «%s»", out.Name)
			}
			fields[field] = true
		}
	}
	return outputs, nil
}

func key(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '_' || r == '-' {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

func resolve(headers []string, profile Profile) []Field {
	aliases := make(map[string][]string, len(defaultAliases))
	for name, values := range defaultAliases {
		aliases[name] = values
	}
	for name, values := range profile.Aliases {
		name = strings.TrimSpace(name)
		if name != "" {
			aliases[name] = append(append([]string(nil), aliases[name]...), values...)
		}
	}
	for name := range profile.Mapping {
		if _, ok := aliases[name]; !ok && strings.TrimSpace(name) != "" {
			aliases[name] = nil
		}
	}
	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, name)
	}
	sort.Strings(names)

	// Explicit matches reserve a source column before aliases and automatic passthrough.
	claimed := make(map[int]bool)
	explicit := make(map[string][]int)
	explicitCount := make(map[int]int)
	for _, name := range names {
		if header := profile.Mapping[name]; header != "" {
			for i, candidate := range headers {
				if candidate == header {
					explicit[name] = append(explicit[name], i)
					explicitCount[i]++
					claimed[i] = true
				}
			}
		}
	}
	matches := make(map[string][]int, len(names))
	autoCount := make(map[int]int)
	for _, name := range names {
		if len(explicit[name]) > 0 {
			continue
		}
		keys := map[string]bool{key(name): true}
		for _, alias := range aliases[name] {
			keys[key(alias)] = true
		}
		for i, header := range headers {
			if !claimed[i] && keys[key(header)] {
				matches[name] = append(matches[name], i)
				autoCount[i]++
			}
		}
	}
	fields := make([]Field, 0, len(names))
	used := make(map[string]bool)
	for _, name := range names {
		candidates, counts := matches[name], autoCount
		if len(explicit[name]) > 0 {
			candidates, counts = explicit[name], explicitCount
		}
		field := Field{Name: name, index: -1}
		if len(candidates) == 1 && counts[candidates[0]] == 1 {
			field.index = candidates[0]
			field.Header = headers[field.index]
		} else {
			for _, index := range candidates {
				field.Candidates = append(field.Candidates, headers[index])
			}
		}
		fields = append(fields, field)
		used[name] = true
	}
	for i, header := range headers {
		if claimed[i] || autoCount[i] > 0 {
			continue
		}
		name := strings.ToLower(header)
		if name == "" {
			name = fmt.Sprintf("column_%d", i+1)
		}
		for used[name] {
			name += fmt.Sprintf("_%d", i+1)
		}
		used[name] = true
		fields = append(fields, Field{Name: name, Header: header, index: i})
	}
	sort.SliceStable(fields, func(i, j int) bool {
		left, right := fields[i].index, fields[j].index
		return left >= 0 && (right < 0 || left < right)
	})
	return fields
}
