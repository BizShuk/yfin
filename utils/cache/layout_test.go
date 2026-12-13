package cache

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncodeLayoutPutsOneRowPerLine(t *testing.T) {
	sheet := map[string]any{
		"date":   "20261211",
		"fields": []string{"證券代號", "證券名稱"},
		"data":   [][]string{{"2330", "台積電  "}, {"00632R", "a,\"b\"]"}},
	}
	got, err := encodeLayout(sheet)
	require.NoError(t, err)
	require.Equal(t, `{
  "data": [
    ["2330","台積電  "],
    ["00632R","a,\"b\"]"]
  ],
  "date": "20261211",
  "fields": ["證券代號","證券名稱"]
}
`, string(got))
}

func TestEncodeLayoutKeepsScalarsAndFlatContainersOnOneLine(t *testing.T) {
	for _, value := range []any{"x", 3, nil, []int{1, 2}, map[string]int{"n": 1}, []int{}, map[string]any{}} {
		got, err := encodeLayout(value)
		require.NoError(t, err)
		want, err := json.Marshal(value)
		require.NoError(t, err)
		require.Equal(t, string(want)+"\n", string(got))
	}
}

func TestEncodeLayoutRoundTripsNestedValues(t *testing.T) {
	value := map[string]any{
		"a": []any{map[string]any{"k": "<&>", "v": []any{1.5, "x"}}, []any{}, "s"},
		"b": map[string]any{"c": map[string]any{"d": []any{true, nil}}},
	}
	got, err := encodeLayout(value)
	require.NoError(t, err)
	require.Contains(t, string(got), `"<&>"`)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(got, &decoded))
	want, _ := json.Marshal(value)
	have, _ := json.Marshal(decoded)
	require.JSONEq(t, string(want), string(have))
}
