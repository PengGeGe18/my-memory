//go:build !android && !ios

package ui

import (
	"errors"

	sqdialog "github.com/sqweek/dialog"
)

// errDialogCancelled 用户取消了文件选择
var errDialogCancelled = errors.New("dialog cancelled")

// pickSaveFile 使用系统原生对话框选择保存路径
func pickSaveFile(title, defaultName string) (string, error) {
	path, err := sqdialog.File().
		Title(title).
		Filter("JSON", "json").
		SetStartFile(defaultName).
		Save()
	if errors.Is(err, sqdialog.ErrCancelled) {
		return "", errDialogCancelled
	}
	return path, err
}

// pickOpenFile 使用系统原生对话框选择要读取的文件
func pickOpenFile(title string) (string, error) {
	path, err := sqdialog.File().
		Title(title).
		Filter("JSON", "json").
		Load()
	if errors.Is(err, sqdialog.ErrCancelled) {
		return "", errDialogCancelled
	}
	return path, err
}
