// Package common 是跨模块共享层：响应协议、查询引擎、树构建、验证码、密码与会员域模型/服务
// 后续按规划 §4.3 落在本目录下。共享层不挂路由，且不得 import app/admin、app/index、app/api
// （由 bootstrap/module_boundary_test.go 的 TestCommonDoesNotImportFeatureModules 守门）。
package common
