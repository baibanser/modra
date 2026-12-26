package auth

import (
	"encoding/json"
	"testing"
)

func TestParseIDsRawLargeInteger(t *testing.T) {
	const bigID int64 = 9007199254740993
	got := parseIDsRaw(json.RawMessage(`[9007199254740993, "9007199254740995"]`))
	if len(got) != 2 || got[0] != bigID || got[1] != 9007199254740995 {
		t.Fatalf("数组大整数 ID 解析异常: %#v", got)
	}
	single := parseIDsRaw(json.RawMessage(`9007199254740993`))
	if len(single) != 1 || single[0] != bigID {
		t.Fatalf("单值大整数 ID 解析异常: %#v", single)
	}
	joined := parseIDsRaw(json.RawMessage(`"9007199254740993, 12"`))
	if len(joined) != 2 || joined[0] != bigID || joined[1] != 12 {
		t.Fatalf("逗号串大整数 ID 解析异常: %#v", joined)
	}
}
