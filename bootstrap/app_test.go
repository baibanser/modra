package bootstrap

import (
	"os"
	"testing"
)

func TestIsServeCommand(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"serve"}, true},
		{[]string{"route:list"}, false},
		{[]string{"admin:clean-temp", "--days", "1"}, false},
		{[]string{"--debug", "serve"}, true},
		{[]string{"--help"}, false},
	}
	for _, tc := range cases {
		if got := isServeCommand(tc.args); got != tc.want {
			t.Errorf("isServeCommand(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestResolveAppDebug(t *testing.T) {
	_ = os.Unsetenv("APP_DEBUG")
	if !resolveAppDebug(true) || resolveAppDebug(false) {
		t.Fatal("未设置 APP_DEBUG 时应保留配置值")
	}
	t.Setenv("APP_DEBUG", "true")
	if !resolveAppDebug(false) {
		t.Fatal("APP_DEBUG=true 应开启")
	}
	t.Setenv("APP_DEBUG", "false")
	if resolveAppDebug(true) {
		t.Fatal("APP_DEBUG=false 应关闭配置中的 true")
	}
}

func TestIsAPIPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/api/v1", true},
		{"/api/v1/user/login", true},
		{"/api/v1/healthz", true},
		{"/api/v10", false},
		{"/admin/api/index/login", false},
		{"/", false},
	}
	for _, tc := range cases {
		if got := isAPIPath(tc.path); got != tc.want {
			t.Errorf("isAPIPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestIsServeCommandSkipsValueFlags(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"--config", "path", "serve"}, true},
		{[]string{"--config=path", "serve"}, true},
		{[]string{"--config", "serve"}, false},
		{[]string{"--config", "path", "route:list"}, false},
		{[]string{"-c", "path", "serve"}, true},
	}
	for _, tc := range cases {
		if got := isServeCommand(tc.args); got != tc.want {
			t.Errorf("isServeCommand(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
