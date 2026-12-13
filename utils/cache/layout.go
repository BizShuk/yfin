package cache

import (
	"bytes"
	"encoding/json"
)

const LAYOUT_INDENT = "  "

// encodeLayout renders value as JSON that stays readable without padding:
// a container holding only scalars is written on one line, and a container
// holding containers puts each element on its own indented line. A T86 sheet
// therefore keeps one key per line and one data row per line, while the
// whitespace an indent-everything encoder spends on every cell is gone.
func encodeLayout(value any) ([]byte, error) {
	var compact bytes.Buffer
	encoder := json.NewEncoder(&compact)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	writeLayout(&out, bytes.TrimRight(compact.Bytes(), "\n"), "")
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// writeLayout writes one compact JSON value; indent is the current line prefix.
func writeLayout(out *bytes.Buffer, value []byte, indent string) {
	if len(value) == 0 || (value[0] != '{' && value[0] != '[') {
		out.Write(value)
		return
	}
	elements := splitElements(value)
	nested := false
	for _, element := range elements {
		if isContainer(element.value) {
			nested = true
			break
		}
	}
	if !nested {
		out.Write(value)
		return
	}
	open, close := value[0], value[len(value)-1]
	child := indent + LAYOUT_INDENT
	out.WriteByte(open)
	for i, element := range elements {
		out.WriteByte('\n')
		out.WriteString(child)
		if element.key != nil {
			out.Write(element.key)
			out.WriteString(": ")
		}
		writeLayout(out, element.value, child)
		if i < len(elements)-1 {
			out.WriteByte(',')
		}
	}
	out.WriteByte('\n')
	out.WriteString(indent)
	out.WriteByte(close)
}

type layoutElement struct {
	key   []byte // quoted object key; nil inside an array
	value []byte
}

func isContainer(value []byte) bool {
	return len(value) > 0 && (value[0] == '{' || value[0] == '[')
}

// splitElements splits a compact object or array into its direct children.
func splitElements(container []byte) []layoutElement {
	isObject := container[0] == '{'
	body := container[1 : len(container)-1]
	var elements []layoutElement
	depth, start, inString, escaped := 0, 0, false, false
	flush := func(end int) {
		part := body[start:end]
		if len(part) == 0 {
			return
		}
		if !isObject {
			elements = append(elements, layoutElement{value: part})
			return
		}
		keyEnd := stringEnd(part)
		elements = append(elements, layoutElement{key: part[:keyEnd], value: part[keyEnd+1:]})
	}
	for i, c := range body {
		switch {
		case escaped:
			escaped = false
		case inString:
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
		case c == ',' && depth == 0:
			flush(i)
			start = i + 1
		}
	}
	flush(len(body))
	return elements
}

// stringEnd returns the index just past the quoted string that opens part.
func stringEnd(part []byte) int {
	for i := 1; i < len(part); i++ {
		switch part[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(part)
}
