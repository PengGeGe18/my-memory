//go:build android || ios

package ui

import "errors"

// errDialogCancelled 用户取消了文件选择
var errDialogCancelled = errors.New("dialog cancelled")

// pickSaveFile 移动端暂不支持系统文件选择
func pickSaveFile(string, string) (string, error) {
	return "", errors.New(T("移动端暂不支持文件选择", "File picker is not supported on mobile"))
}

// pickOpenFile 移动端暂不支持系统文件选择
func pickOpenFile(string) (string, error) {
	return "", errors.New(T("移动端暂不支持文件选择", "File picker is not supported on mobile"))
}
