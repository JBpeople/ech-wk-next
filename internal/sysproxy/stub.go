//go:build !windows

package sysproxy

import "errors"

type unsupportedController struct{}

func newPlatformController(string) Controller { return &unsupportedController{} }
func (*unsupportedController) Enable(string) error {
	return errors.New("当前首版仅支持 Windows 系统代理")
}
func (*unsupportedController) Disable() error { return nil }
func (*unsupportedController) Enabled() bool  { return false }
