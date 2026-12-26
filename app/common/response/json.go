package response

import "encoding/json"

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{"code":0,"msg":"操作失败","data":null,"url":null,"wait":3}`)
	}
	return b
}
