//go:build !windows

package autostart

import "errors"

func setPlatform(bool) error { return errors.New("当前首版仅支持 Windows 开机启动") }
