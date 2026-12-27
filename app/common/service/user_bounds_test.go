package service

import (
	"testing"
)

func TestUserValueBounds(t *testing.T) {
	if err := checkUserMoneyBounds(parseMaxUserMoney()); err != nil {
		t.Fatalf("上限金额应允许: %v", err)
	}
	over, _ := parseMoneyStrict("100000000", false)
	if err := checkUserMoneyBounds(over); err == nil {
		t.Fatal("超出 NUMERIC(10,2) 的余额应被拒绝")
	}
	if err := checkUserScoreBounds(maxInt32Value); err != nil {
		t.Fatalf("int32 最大积分应允许: %v", err)
	}
	if err := checkUserScoreBounds(maxInt32Value + 1); err == nil {
		t.Fatal("超出 int32 的积分应被拒绝")
	}
}
