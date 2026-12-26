package general

import (
	"encoding/json"
	"testing"
)

func TestParseIDsLargeInteger(t *testing.T) {
	const bigID int64 = 9007199254740993
	got := parseIDs(json.RawMessage(`[9007199254740993, "9007199254740995"]`))
	if len(got) != 2 || got[0] != bigID || got[1] != 9007199254740995 {
		t.Fatalf("附件 ID 解析异常: %#v", got)
	}
}
